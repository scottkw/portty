package sftptab

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode"
)

// ErrNoTrash is what the function given to Trash returns for a disk without one.
var ErrNoTrash = errors.New("this disk has no Trash")

// Trash moves items of a folder on show on the Mac to the Trash, one by one. What it doesn't
// take stays: nothing on the Mac is ever removed in another way. The Problem is the first
// one's, with the code no_trash for ErrNoTrash.
func (t *Tab) Trash(in int, items []int, trash func(path string) error) Changed {
	return t.changing(Mac, in, func(p *pane, f *folder, in place) Changed {
		names := make([]string, len(items))
		for i, id := range items {
			item, ok := f.items[id]
			if !ok {
				return Changed{Problem: failed(errGone, ""), Failed: len(items)}
			}
			names[i] = item.name
		}
		var c Changed
		for _, name := range names {
			_, err := in.lstat(name)
			if err == nil {
				err = trash(p.side.join(f.path, name)) // of a link its own path
			}
			if err == nil {
				continue
			}
			if c.Failed++; c.Failed > 1 {
				continue
			}
			if c.Problem = failed(err, name); errors.Is(err, ErrNoTrash) {
				c.Problem.Code = "no_trash"
			}
		}
		if c.Failed < len(items) {
			t.changedIn(Mac, f.path)
		}
		return c
	})
}

// Count is the open question of a delete on the server: what it is about, and what was
// found inside so far.
type Count struct {
	ID     int    `json:"id"`
	Items  int    `json:"items"` // everything inside, the selected items not included
	Links  bool   `json:"links"` // some are links, selected or inside
	Done   bool   `json:"done"`
	Reason string `json:"reason"` // set: some folder couldn't be read, there may be more

	Of      int      `json:"of"`      // how many items are selected
	Kind    string   `json:"kind"`    // of the one item, as in Item; "" for several
	Folders bool     `json:"folders"` // some of them are folders
	Path    string   `json:"path"`    // of the one item, or of the folder that several are in
	Names   []string `json:"names"`   // the first five
}

// asked is a Count with what it counts. Tab.mu guards it, but for what the count itself does with r.
type asked struct {
	Count
	r     *transfer // has no row yet; its batch notes what the user gives a name to meanwhile
	again *transfer // the row it repeats
	stop  context.CancelFunc
}

var (
	errHome     = errors.New("it's your home folder, or your home folder is in it")
	errWhere    = errors.New("the server doesn't say where the folder really is")
	errNotEmpty = errors.New("it isn't empty")
	errAnswer   = errors.New("the server's answer makes no sense")
)

// CountDelete opens the question whether to delete items of a folder on show on the server,
// in place of the one before, and counts what is inside. The code home_folder refuses the
// user's home folder and those that it is in.
func (t *Tab) CountDelete(in int, items []int) (Count, Problem) {
	p, f := t.kept(Server, in)
	if p == nil {
		return Count{}, failed(errLost, "")
	}
	if f == nil || len(items) == 0 {
		return Count{}, failed(errGone, "")
	}
	roots := make([]piece, len(items))
	for i, id := range items {
		item, ok := f.items[id]
		if !ok {
			return Count{}, failed(errGone, "")
		}
		roots[i] = piece{name: item.name, kind: item.kind, in: -1}
	}
	return t.askDelete(p.side.(remote), f.path, roots, nil)
}

// CountDeleteAgain opens it for the selected items that a failed delete left.
func (t *Tab) CountDeleteAgain(row int) (Count, Problem) {
	p := t.pane(Server)
	if p == nil {
		return Count{}, failed(errLost, "")
	}
	t.mu.Lock()
	i := slices.IndexFunc(t.queue.rows, func(r *transfer) bool {
		return r.ID == row && r.Kind == RowDelete && (r.State == RowFailed || r.State == RowPartly)
	})
	if i < 0 {
		t.mu.Unlock()
		return Count{}, failed(errGone, "")
	}
	r := t.queue.rows[i]
	roots := r.roots()
	t.mu.Unlock()
	return t.askDelete(p.side.(remote), r.to, roots, r)
}

// roots are the selected items of a delete that are still there, with nothing known of
// their content.
func (r *transfer) roots() (roots []piece) {
	for _, p := range r.all[:r.Of] {
		if p.state != markCopied {
			roots = append(roots, piece{name: p.name, kind: p.kind, in: -1})
		}
	}
	return roots
}

func newDelete(dir, real string, roots []piece) *transfer {
	r := &transfer{from: dir, to: dir, real: real, all: roots}
	r.Kind, r.Folder, r.Of = RowDelete, true, len(roots)
	if len(roots) == 1 {
		r.from = path.Join(dir, roots[0].name)
		r.Name, _ = shown(roots[0].name)
	}
	r.From, _ = shown(r.from)
	return r
}

func (t *Tab) askDelete(server remote, dir string, roots []piece, again *transfer) (Count, Problem) {
	in, home, err := server.grounds(dir)
	if err == nil && again != nil && again.real != in.dir {
		err = errTaken
	}
	if err != nil {
		return Count{}, failed(err, path.Base(dir))
	}
	for _, p := range roots {
		if p.kind == "link" { // only the link would go
			continue
		}
		switch err := home.spare(in, []string{p.name}); {
		case errors.Is(err, errHome):
			return Count{}, named("home_folder", p.name)
		case err != nil:
			return Count{}, failed(err, p.name)
		}
	}

	c := &asked{r: newDelete(dir, in.dir, roots), again: again}
	c.r.batch = newBatch()
	c.r.spare = func(way []string) error { return home.spare(in, way) }
	c.Of, c.Path = c.r.Of, c.r.From
	if c.Of == 1 {
		c.Kind = roots[0].kind
	}
	for i, p := range roots {
		c.Folders = c.Folders || p.kind == "folder"
		if i < 5 {
			name, _ := shown(p.name)
			c.Names = append(c.Names, name)
		}
	}
	c.look()

	t.mu.Lock()
	defer t.mu.Unlock()
	q := &t.queue
	if t.state.Link != LinkUp || q.closing || t.server.side.(remote).client != server.client {
		return Count{}, failed(errLost, "")
	}
	q.stopCount()
	for _, r := range q.rows { // what these write is newer than what the question is about
		if r.unfinished() && r.making != "" {
			c.r.batch.given = append(c.r.batch.given, r.making)
		}
	}
	t.asked++
	c.ID = t.asked
	var ctx context.Context
	ctx, c.stop = context.WithCancel(context.Background())
	q.count = c
	q.working.Go(func() { t.countAll(ctx, c, in) })
	t.watch()
	t.changed()
	return c.Count, Problem{}
}

func (t *Tab) countAll(ctx context.Context, c *asked, in place) {
	err := t.walk(ctx, c.r, in)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.queue.count != c {
		return
	}
	if err != nil { // the link is lost
		t.queue.stopCount()
	} else {
		c.look()
		c.Done = true
		if i := slices.IndexFunc(c.r.all, func(p piece) bool { return p.state == markFailed }); i >= 0 {
			c.Reason = c.r.all[i].why
		}
	}
	t.changed()
}

// look takes the numbers from the pieces found so far.
func (c *asked) look() {
	c.Items = len(c.r.all) - c.Of
	c.Links = slices.ContainsFunc(c.r.all, func(p piece) bool { return p.kind == "link" })
}

// stopCount closes the open question. Tab.mu is held.
func (q *queue) stopCount() {
	if q.count != nil {
		q.count.stop()
		q.count = nil
	}
}

// StopDelete closes the question id without a delete.
func (t *Tab) StopDelete(id int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if c := t.queue.count; c != nil && c.ID == id {
		t.queue.stopCount()
		t.changed()
	}
}

// DeleteItems deletes what the open question id is about, once it is counted: as a row that
// reads the folders again. It closes the question, also when an update keeps it from starting.
func (t *Tab) DeleteItems(id int) Problem {
	t.tabs.mu.Lock() // as in start
	defer t.tabs.mu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	q := &t.queue
	c := q.count
	if c == nil || c.ID != id || !c.Done {
		return Problem{Code: "cancelled"}
	}
	q.stopCount()
	r := newDelete(c.r.to, c.r.real, c.r.roots())
	r.batch = c.r.batch
	problem := t.enlist([]*transfer{r})
	if problem.Code == "" {
		q.rows = slices.DeleteFunc(q.rows, func(r *transfer) bool { return r == c.again })
	}
	t.changed()
	return problem
}

// erase deletes what r stands for: the last piece first, so a folder after all that is in it.
//
// shortcut: one after the other, each two round trips. Ask for several at once if folders of
// many small files prove too slow.
func (t *Tab) erase(ctx context.Context, r *transfer, server remote) error {
	in, home, err := server.grounds(r.to)
	if err != nil {
		return err
	}
	if in.dir != r.real {
		return errTaken
	}
	defer t.changedIn(Server, r.to)
	r.spare = func(way []string) error { return home.spare(in, way) }
	for i := range r.Of {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := &r.all[i]
		info, err := in.remote.look(in.at(p.name))
		is := p.kind
		if err == nil {
			switch is = kind(info.Mode()); {
			case is == "link": // only the link goes, whatever it was before
			case is != p.kind:
				err = errTaken
			default:
				err = r.spare([]string{p.name})
			}
		}
		if err != nil && stops(ctx, err) {
			return err
		}
		t.mu.Lock()
		if p.kind = is; err != nil {
			r.fail(i, err)
		}
		t.mu.Unlock()
	}
	if err := t.walk(ctx, r, in); err != nil {
		return err
	}

	holds := make([]bool, len(r.all)) // folders with something left in them
	for i := len(r.all) - 1; i >= 0; i-- {
		p := &r.all[i]
		if p.state == markOpen {
			if err := ctx.Err(); err != nil {
				return err
			}
			err := errNotEmpty
			if !holds[i] {
				err = t.eraseOne(ctx, r, in, i)
			}
			if err != nil && stops(ctx, err) {
				return err
			}
			t.mu.Lock()
			if p.state = markCopied; err != nil {
				r.fail(i, err)
			}
			if p.in < 0 {
				t.queue.receive(r, r.to)
			}
			t.mu.Unlock()
		}
		if p.in >= 0 && p.state == markFailed && p.why != errGone.Error() {
			holds[p.in] = true
		}
	}
	return nil
}

// eraseOne deletes piece i, a folder only when it is empty. SFTP has no request that asks and
// deletes in one step, so an instant is left in which something else can take the name.
func (t *Tab) eraseOne(ctx context.Context, r *transfer, in serverPlace, i int) error {
	way := r.way(i, false)
	name := way[len(way)-1]
	from, err := in.sub(way[:len(way)-1]...) // looks at every folder of the path, that none is a link
	if err != nil {
		return err
	}
	t.mu.Lock()
	other := r.batch.isGiven(spot{r.to, way[0]})
	t.mu.Unlock()
	if other {
		return errTaken
	}
	if r.all[i].kind != "folder" {
		return unlink(from, name)
	}
	err = from.rmdir(name)
	if err != nil && !gone(err) && !errors.Is(err, fs.ErrPermission) && !errors.Is(err, errLost) { // SFTP has no word for it
		if items, lerr := list(ctx, from, []string{name}); lerr == nil && len(items) > 0 {
			return errNotEmpty
		}
	}
	return err
}

// look is lstat, for which an answer without attributes is an error: of the status OK the library makes nil.
func (r remote) look(path string) (fs.FileInfo, error) {
	info, err := r.lstat(path)
	if err == nil && info == nil {
		err = errAnswer
	}
	return info, err
}

// unlink removes what isn't a folder. After a refusal the library asks what it is, and
// panics when the answer to that is the status OK.
func unlink(in place, name string) (err error) {
	defer func() {
		if recover() != nil {
			err = errAnswer
		}
	}()
	return in.remove(name)
}

// house is the real path of the user's home folder on the server, name by name.
type house []string

// grounds are the real folder behind dir and the home folder. Neither has a link in its path,
// and every later step in the folder looks that this stays so.
func (r remote) grounds(dir string) (serverPlace, house, error) {
	in, err := r.ground(dir)
	if err != nil {
		return in, nil, err
	}
	home, err := r.ground(".")
	if err != nil && !gone(err) { // a home folder that doesn't exist is no reason against a delete
		return in, nil, err
	}
	return in, steps(home.dir), nil
}

func (r remote) ground(dir string) (serverPlace, error) {
	real, err := r.client.RealPath(dir)
	if err != nil {
		return serverPlace{}, said(err)
	}
	if !path.IsAbs(real) {
		return serverPlace{}, errWhere
	}
	in := serverPlace{remote: r, dir: "/"}
	names := steps(real)
	in.dir, in.deep = path.Join("/", path.Join(names...)), len(names)
	if err = in.same(); errors.Is(err, errMoved) {
		err = errWhere
	}
	return in, err
}

func steps(full string) []string {
	return strings.FieldsFunc(path.Clean(full), func(c rune) bool { return c == '/' })
}

// spare is errHome for the home folder and those it is in. way leads there from in; it isn't a link.
//
// A disk can ignore capitals, write an accent in two ways, and show a folder at two places
// without a link, as macOS does below /System/Volumes/Data. So a folder that has a name of
// the home folder's path, and looks the same, counts as that one.
func (h house) spare(in serverPlace, way []string) error {
	way = append(steps(in.dir), way...)
	if len(way) <= len(h) && slices.EqualFunc(way, h[:len(way)], strings.EqualFold) {
		return errHome
	}
	odd := func(name string) bool {
		return strings.ContainsFunc(name, func(r rune) bool { return r > unicode.MaxASCII })
	}
	name := way[len(way)-1]
	for i, own := range h {
		if !strings.EqualFold(name, own) && (!odd(name) || !odd(own)) {
			continue
		}
		this, err := in.remote.look("/" + path.Join(way...))
		if err != nil {
			return err
		}
		that, err := in.remote.look("/" + path.Join(h[:i+1]...))
		if err != nil && !gone(err) {
			return err
		}
		if err == nil && lookAt(this) == lookAt(that) {
			return errHome
		}
	}
	return nil
}
