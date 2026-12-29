package sftptab

import (
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"syscall"
)

// Changed is what became of a change that the user made to the items of a folder.
//
// The codes of its Problem, beside failed and those for a folder that can't be opened:
// exists (Name: what has it; for a move the folder it is in), bad_name, into_itself,
// other_disk (Name: the folder), and moved_part: a change of capitals stopped halfway and
// the item is called Name now, or may be with may_be_moved.
type Changed struct {
	Problem Problem `json:"problem"`
	Select  int     `json:"select"` // the new or renamed item: it has this ID when the folder is read again
	Failed  int     `json:"failed"` // how many items weren't moved, put into the Trash or changed
}

var errOtherDisk = errors.New("the folder is on another disk")

// refused is why something couldn't get the name name.
func refused(err error, name string) Changed {
	p := named("failed", name)
	switch {
	case errors.Is(err, errExists):
		p.Code = "exists"
	case errors.Is(err, errName):
		p.Code = "bad_name"
	default:
		p.Reason = reason(err)
	}
	return Changed{Problem: p}
}

// strayed is the error of a change of capitals that stopped halfway: the item is called
// name now, or may be when that is unsure.
type strayed struct {
	error
	name   string
	unsure bool
}

// moveNew gives the item old of from the name name in to, which nothing may have.
func moveNew(from place, old string, to place, name string) error {
	if beforeCommit != nil {
		beforeCommit()
	}
	return to.bring(from, old, name)
}

// rename gives an item another name. Where a disk takes the two for the same name, so that
// the item is in its own way, it goes by a name of its own; each step refuses a name that
// exists, so a second item that differs only in capitals is safe.
func rename(in place, old, name string) error {
	err := moveNew(in, old, in, name)
	if !errors.Is(err, errExists) || in.spelling(name) != old {
		return err
	}
	var sent unanswered
	own := ownName(old)
	if err = moveNew(in, old, in, own); err != nil {
		if errors.As(err, &sent) {
			return strayed{err, own, true}
		}
		return err
	}
	if err = moveNew(in, own, in, name); err == nil {
		return nil
	}
	if errors.As(err, &sent) {
		return strayed{err, own, true}
	}
	if back := moveNew(in, own, in, old); back != nil {
		return strayed{err, own, errors.As(back, &sent)}
	}
	return err
}

// changing calls do with a folder on show, open for a change. A tab that closes waits for it.
func (t *Tab) changing(side string, id int, do func(p *pane, f *folder, in place) Changed) Changed {
	p, f := t.kept(side, id)
	if p == nil {
		return Changed{Problem: failed(errLost, "")}
	}
	if f == nil {
		return Changed{Problem: failed(errGone, "")}
	}
	t.mu.Lock()
	closing := t.queue.closing
	if !closing {
		t.queue.working.Add(1)
	}
	t.mu.Unlock()
	if closing {
		return Changed{Problem: Problem{Code: "cancelled"}}
	}
	defer t.queue.working.Done()
	in, err := p.side.place(f.path)
	if err != nil {
		return Changed{Problem: failed(err, path.Base(f.path))}
	}
	defer in.close()
	return do(p, f, in)
}

// NewFolder makes a folder in a folder on show.
func (t *Tab) NewFolder(side string, in int, name string) Changed {
	return t.changing(side, in, func(p *pane, f *folder, in place) Changed {
		t.give(p, f.path, name)
		if err := newFolder(in, name); err != nil {
			return refused(err, name)
		}
		t.changedIn(side, f.path)
		return Changed{Select: p.renamed(f.id, "", name)}
	})
}

func newFolder(in place, name string) error {
	if err := check(name); err != nil {
		return err
	}
	if beforeCommit != nil {
		beforeCommit()
	}
	if mac, ok := in.(*macPlace); ok { // its mkdir gives the mark of a download
		err := mac.root.Mkdir(name, fs.ModePerm)
		if errors.Is(err, fs.ErrExist) {
			err = errExists
		}
		return err
	}
	_, err := in.mkdir(name, fs.ModePerm)
	return err
}

// Rename gives an item of a folder on show another name.
func (t *Tab) Rename(side string, in, item int, name string) Changed {
	return t.changing(side, in, func(p *pane, f *folder, in place) Changed {
		is, ok := f.items[item]
		if !ok {
			return refused(errGone, name)
		}
		if name == is.name {
			return Changed{Select: item}
		}
		t.give(p, f.path, name)
		err := rename(in, is.name, name)
		var s strayed
		switch {
		case errors.As(err, &s):
			problem := Problem{Code: "moved_part", Reason: reason(s.error)}
			problem.Name, _ = shown(s.name)
			if s.unsure {
				problem.Code = "may_be_moved"
				return Changed{Problem: problem}
			}
			t.changedIn(side, f.path)
			return Changed{Problem: problem, Select: p.renamed(f.id, is.name, s.name)}
		case err != nil:
			return refused(err, name)
		}
		t.changedIn(side, f.path)
		return Changed{Select: p.renamed(f.id, is.name, name)}
	})
}

// Move moves items of a folder on show into another folder of the same side, one by one.
// Those that can't stay where they are, and nothing is undone. With one cause for all of
// them that is the Problem, else the first one's.
func (t *Tab) Move(side string, from int, items []int, to Target) Changed {
	return t.changing(side, from, func(p *pane, f *folder, in place) Changed {
		all := func(problem Problem) Changed { return Changed{Problem: problem, Failed: len(items)} }
		moving := make([]entry, len(items))
		for i, id := range items {
			var ok bool
			if moving[i], ok = f.items[id]; !ok {
				return all(failed(errGone, ""))
			}
		}
		_, base := t.kept(side, to.Folder)
		dir, problem := p.target(to, base)
		if problem.Code != "" {
			return all(problem)
		}
		if dir == f.path {
			return Changed{}
		}
		for _, item := range moving {
			if item.kind != "folder" {
				continue
			}
			inside, err := p.side.inside(dir, p.side.join(f.path, item.name))
			if inside {
				return all(named("into_itself", item.name))
			}
			if err != nil && !gone(err) { // what is gone says so when its turn comes
				return all(failed(err, item.name))
			}
		}
		into, err := p.side.place(dir)
		if err != nil {
			return all(failed(err, path.Base(dir)))
		}
		defer into.close()

		var c Changed
		var first Problem // as a sentence about one item
		for i, item := range moving {
			t.give(p, dir, item.name)
			err := moveNew(in, item.name, into, item.name)
			if err == nil {
				continue
			}
			if errors.Is(err, syscall.EXDEV) {
				err = errOtherDisk
			}
			one := named("failed", item.name)
			one.Reason = reason(err)
			why := one
			switch {
			case errors.Is(err, errExists):
				why = named("exists", path.Base(dir))
			case errors.Is(err, errOtherDisk):
				why = named("other_disk", path.Base(dir))
			}
			if c.Failed++; c.Failed == 1 {
				c.Problem, first = why, one
			} else if why.Code != c.Problem.Code {
				c.Problem = first
			}
			if errors.Is(err, errLost) {
				c.Failed += len(moving) - i - 1
				break
			}
		}
		if c.Failed < len(moving) {
			t.changedIn(side, f.path, dir)
		}
		return c
	})
}

// target is the full path of the folder that to means; base is the folder it names.
func (p *pane) target(to Target, base *folder) (string, Problem) {
	switch {
	case base == nil:
		return "", failed(errGone, "")
	case to.Typed != "":
		full, err := p.full(to.Typed, base)
		if err != nil {
			return "", failed(err, "")
		}
		info, err := p.side.stat(full)
		if gone(err) || err == nil && !info.IsDir() {
			return "", named("no_folder", to.Typed)
		}
		if err != nil {
			return "", failed(err, path.Base(full))
		}
		return full, Problem{}
	case to.Up:
		return p.side.parent(base.path), Problem{}
	case to.Item != 0:
		in := base.items[to.Item]
		if in.kind != "folder" {
			return "", failed(errGone, "")
		}
		return p.side.join(base.path, in.name), Problem{}
	}
	return base.path, Problem{}
}

// give notes, before it happens, that the user gives this name to something in dir: no
// earlier answer for all transfers may replace that, and no delete that was asked about before may take it.
func (t *Tab) give(p *pane, dir, name string) {
	if !usable(name) {
		return
	}
	full := p.side.join(dir, name)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.queue.give(full, func(*transfer) bool { return true })
}

// give notes it for the rows that aren't over and the open question of a delete. Tab.mu is held.
func (q *queue) give(full string, to func(*transfer) bool) {
	note := func(b *batch) {
		if !slices.Contains(b.given, full) {
			b.given = append(b.given, full)
		}
	}
	for _, r := range q.rows {
		if r.unfinished() && to(r) {
			note(r.batch)
		}
	}
	if q.count != nil {
		note(q.count.r.batch)
	}
}

// changedIn lets the other pane read again when it shows one of these folders, too: the
// server can be this same Mac. The pane of the change does so by itself.
func (t *Tab) changedIn(side string, dirs ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case side == Server && slices.Contains(dirs, t.mac.onShow()):
		t.set(func(s *State) { s.MacGot++ })
	case side == Mac && t.server != nil && slices.Contains(dirs, t.server.onShow()):
		t.set(func(s *State) { s.ServerGot++ })
	}
}

// renamed notes that the item old of a folder is called name now, "" for a new folder, and
// returns its ID, which stays the same.
func (p *pane) renamed(in int, old, name string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, f := range p.kept {
		if f.id != in {
			continue
		}
		if id, ok := f.ids[name]; ok { // the folder was read meanwhile
			return id
		}
		id, ok := f.ids[old]
		is := f.items[id]
		if !ok {
			id, is.kind = p.newID(), "folder"
		}
		is.name = name
		next := &folder{id: f.id, path: f.path, ids: maps.Clone(f.ids), items: maps.Clone(f.items)}
		delete(next.ids, old)
		next.ids[name], next.items[id] = id, is
		p.kept[i] = next
		return id
	}
	return 0
}
