package sshconn

// A config that throws known hosts away would hide a changed host key: ssh has
// nothing to compare with and only asks about a "new" host. Such a host gets the
// normal file back.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// maxHops bounds the jump hosts followed before the override covers them all.
const maxHops = 16

// rejected is ssh's own refusal to evaluate the config; said is its message.
type rejected struct{ said []byte }

func (rejected) Error() string { return "ssh can't evaluate its config" }

// knownHostsOverrides returns the lines the wrapper needs above its includes so
// that t, and each jump host its config names, keep their host keys. It runs
// `ssh -G`, which connects to nothing but runs the user's `Match exec` commands.
//
// shortcut: a ProxyCommand the user wrote (`ssh -W …`) is a separate ssh that
// reads neither the wrapper nor these lines; covering it means rewriting the
// user's command.
func knownHostsOverrides(ctx context.Context, t Target, wrapper string) (lines []string, err error) {
	f, err := files()
	if err != nil {
		return nil, err
	}
	env := sshEnv(os.Environ(), f.agentDir)
	everywhere := []string{"Host *", "UserKnownHostsFile " + f.knownHosts}

	hosts := []Target{{Host: t.Host, User: t.User, Port: t.Port}} // the destination, then its hops
	seen := map[Target]bool{hosts[0]: true}
	named := map[string]bool{}
	for i := 0; i < len(hosts); i++ {
		h := hosts[i]
		discards, jumps, err := evaluate(ctx, h, wrapper, env)
		if err != nil {
			return nil, err
		}
		if discards && !named[h.Host] {
			if !ValidAlias(h.Host) { // only the destination gets this far
				return everywhere, nil
			}
			named[h.Host] = true
			lines = append(lines, "Host "+h.Host, "UserKnownHostsFile "+f.knownHosts)
		}
		for _, jump := range jumps {
			hop := parseHop(jump)
			// A name a Host line can't hold, or that ssh would read otherwise: it
			// prints tokens such as %r unexpanded.
			if !ValidAlias(hop.Host) || strings.Contains(jump, "%") {
				return everywhere, nil
			}
			if seen[hop] {
				continue
			}
			if len(seen) > maxHops { // seen holds the destination too
				return everywhere, nil
			}
			seen[hop] = true
			hosts = append(hosts, hop)
		}
	}
	return lines, nil
}

// evaluate asks ssh what it would use for h: whether it throws known hosts
// away, and the jump hosts it names.
func evaluate(ctx context.Context, h Target, wrapper string, env []string) (discards bool, jumps []string, err error) {
	args := []string{"-G", "-F", wrapper}
	if h.User != "" {
		args = append(args, "-l", h.User)
	}
	if h.Port != 0 {
		args = append(args, "-p", strconv.Itoa(h.Port))
	}
	cmd := exec.CommandContext(ctx, sshPath, append(args, "--", h.Host)...)
	cmd.Env = env
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	cmd.WaitDelay = time.Second // a `Match exec` can leave a program on the pipes
	if err := cmd.Run(); cmd.ProcessState == nil {
		return false, nil, fmt.Errorf("can't start ssh: %w", err)
	} else if !cmd.ProcessState.Success() {
		return false, nil, rejected{said.Bytes()}
	}
	for line := range strings.Lines(out.String()) {
		name, value, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		switch name {
		case "userknownhostsfile":
			discards = true
			for _, file := range strings.Fields(value) {
				discards = discards && (file == "/dev/null" || strings.EqualFold(file, "none"))
			}
		case "proxyjump":
			if !strings.EqualFold(value, "none") {
				jumps = strings.Split(value, ",")
			}
		}
	}
	return discards, jumps, nil
}

// parseHop reads one ProxyJump hop as ssh prints it: [user@]host[:port],
// with [] around an IPv6 address, or ssh://[user@]host[:port].
func parseHop(s string) Target {
	var t Target
	s = strings.TrimSuffix(strings.TrimPrefix(s, "ssh://"), "/")
	if i := strings.LastIndexByte(s, '@'); i >= 0 {
		t.User, s = s[:i], s[i+1:]
	}
	port := ""
	if rest, ok := strings.CutPrefix(s, "["); ok {
		s, port, _ = strings.Cut(rest, "]")
		port = strings.TrimPrefix(port, ":")
	} else if strings.Count(s, ":") == 1 { // more colons: a bare IPv6 address
		s, port, _ = strings.Cut(s, ":")
	}
	t.Host = s
	t.Port, _ = strconv.Atoi(port) // none: the config decides
	return t
}
