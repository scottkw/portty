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

// hostConfig is what `ssh -G` says ssh would use for one host.
type hostConfig struct {
	discards     bool     // every known-hosts file is thrown away
	jumps        []string // ProxyJump's hops
	localCommand string   // the user's own, when their config permits it
	logLevel     string
	prompts      int      // how often ssh asks for one passphrase
	identities   []string // the key files ssh would try, as it names them
	// Where a sign-in goes (contract 7), and every jump host on the way.
	user, hostName, port, proxyCommand string
	chain                              []string
}

// identity is the server and the user as ssh evaluates them: user@host:port.
func (c hostConfig) identity() string { return c.user + "@" + c.hostName + ":" + c.port }

// rejected is ssh's own refusal to evaluate the config; said is its message.
type rejected struct{ said []byte }

func (rejected) Error() string { return "ssh can't evaluate its config" }

// knownHostsOverrides returns the lines the wrapper needs above its includes so
// that t, and each jump host its config names, keep their host keys, and what
// the config says for t itself. It runs `ssh -G`, which connects to nothing but runs the user's `Match exec` commands.
//
// shortcut: a ProxyCommand the user wrote (`ssh -W …`) is a separate ssh that
// reads neither the wrapper nor these lines; covering it means rewriting the
// user's command.
func knownHostsOverrides(ctx context.Context, t Target, wrapper string) (lines []string, own hostConfig, err error) {
	f, err := files()
	if err != nil {
		return nil, own, err
	}
	env := sshEnv(os.Environ(), f.agentDir)
	everywhere := []string{"Host *", "UserKnownHostsFile " + f.knownHosts}

	hosts := []Target{{Host: t.Host, User: t.User, Port: t.Port}} // the destination, then its hops
	seen := map[Target]bool{hosts[0]: true}
	named := map[string]bool{}
	for i := 0; i < len(hosts); i++ {
		h := hosts[i]
		c, err := evaluate(ctx, h, wrapper, env)
		if err != nil {
			return nil, own, err
		}
		if i == 0 {
			own = c
		}
		own.chain = append(own.chain, c.jumps...)
		if c.discards && !named[h.Host] {
			if !ValidAlias(h.Host) { // only the destination gets this far
				return everywhere, own, nil
			}
			named[h.Host] = true
			lines = append(lines, "Host "+h.Host, "UserKnownHostsFile "+f.knownHosts)
		}
		for _, jump := range c.jumps {
			hop := parseHop(jump)
			// A name a Host line can't hold, or that ssh would read otherwise: it
			// prints tokens such as %r unexpanded.
			if !ValidAlias(hop.Host) || strings.Contains(jump, "%") {
				return everywhere, own, nil
			}
			if seen[hop] {
				continue
			}
			if len(seen) > maxHops { // seen holds the destination too
				return everywhere, own, nil
			}
			seen[hop] = true
			hosts = append(hosts, hop)
		}
	}
	return lines, own, nil
}

// evaluate asks ssh what it would use for h.
func evaluate(ctx context.Context, h Target, wrapper string, env []string) (c hostConfig, err error) {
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
		return c, fmt.Errorf("can't start ssh: %w", err)
	} else if !cmd.ProcessState.Success() {
		return c, rejected{said.Bytes()}
	}
	permitted, localCommand := false, ""
	for line := range strings.Lines(out.String()) {
		name, value, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		switch name {
		case "userknownhostsfile":
			c.discards = true
			for _, file := range strings.Fields(value) {
				c.discards = c.discards && (file == "/dev/null" || strings.EqualFold(file, "none"))
			}
		case "proxyjump":
			if !strings.EqualFold(value, "none") {
				c.jumps = strings.Split(value, ",")
			}
		case "permitlocalcommand":
			permitted = value == "yes"
		case "localcommand": // printed as written, tokens and all
			localCommand = value
		case "numberofpasswordprompts":
			c.prompts, _ = strconv.Atoi(value)
		case "identityfile":
			c.identities = append(c.identities, value)
		case "loglevel":
			c.logLevel = strings.ToUpper(value)
		case "user":
			c.user = value
		case "hostname":
			c.hostName = value
		case "port":
			c.port = value
		case "proxycommand":
			if !strings.EqualFold(value, "none") {
				c.proxyCommand = value
			}
		}
	}
	if permitted {
		c.localCommand = localCommand
	}
	return c, nil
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
