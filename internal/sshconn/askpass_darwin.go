package sshconn

/*
#include <libproc.h>
#include <stdlib.h>
#include <sys/proc_info.h>

// 1 when the standard output of pid is a pipe that owner holds the other end of.
static int pc_output_to(int pid, int owner) {
	struct pipe_fdinfo out, held;
	if (proc_pidfdinfo(pid, 1, PROC_PIDFDPIPEINFO, &out, sizeof out) != (int)sizeof out || !out.pipeinfo.pipe_peerhandle) {
		return 0;
	}
	int size = proc_pidinfo(owner, PROC_PIDLISTFDS, 0, NULL, 0);
	if (size <= 0) {
		return 0;
	}
	struct proc_fdinfo *fds = malloc(size);
	if (!fds) {
		return 0;
	}
	size = proc_pidinfo(owner, PROC_PIDLISTFDS, 0, fds, size);
	int found = 0;
	for (int i = 0; !found && i < size / (int)sizeof *fds; i++) {
		found = fds[i].proc_fdtype == PROX_FDTYPE_PIPE &&
			proc_pidfdinfo(owner, fds[i].proc_fd, PROC_PIDFDPIPEINFO, &held, sizeof held) == (int)sizeof held &&
			held.pipeinfo.pipe_handle == out.pipeinfo.pipe_peerhandle;
	}
	free(fds);
	return found;
}
*/
import "C"

import (
	"os"
	"unsafe"
)

// answersTo reports whether pid is Portty's own helper and writes to a pipe that
// owner reads, as the helper ssh starts does. Any command in the ssh config is a
// child of ssh too, and could run the helper with its output in a file, or
// another program that asks the socket itself.
func answersTo(pid, owner int) bool {
	return C.pc_output_to(C.int(pid), C.int(owner)) != 0 && isPortty(pid)
}

// isPortty reports whether pid runs the program file this process runs.
func isPortty(pid int) bool {
	buf := make([]byte, C.PROC_PIDPATHINFO_MAXSIZE)
	n := C.proc_pidpath(C.int(pid), unsafe.Pointer(&buf[0]), C.uint32_t(len(buf)))
	if n <= 0 {
		return false
	}
	theirs, err := os.Stat(string(buf[:n]))
	if err != nil {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	ours, err := os.Stat(exe)
	return err == nil && os.SameFile(theirs, ours)
}
