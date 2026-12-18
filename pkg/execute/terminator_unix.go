//go:build unix

package execute

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// terminateTree sends SIGINT to the process tree and starts the kill_after timer.
// It's called with t.mu held.
func (t *terminator) terminateTree() {
	t.signalTree(syscall.SIGINT)
	if t.timeout.KillAfter > 0 {
		t.timer = time.AfterFunc(t.timeout.KillAfter, t.killTreeAfterTimeout)
	}
}

// killTree sends SIGKILL to the process tree.
// It's called with t.mu held.
func (t *terminator) killTree() {
	t.signalTree(syscall.SIGKILL)
}

// signalTree sends sig to the shell and its descendants.
// The descendants are listed before the shell is signaled,
// because the children of the shell are reparented to init as soon as the shell exits.
// Parents are signaled before children.
func (t *terminator) signalTree(sig syscall.Signal) {
	pids, err := listDescendants(t.cmd.Process.Pid)
	if err != nil {
		t.warnf("list child processes of the command to send a signal to them: %v", err)
	}
	if err := t.cmd.Process.Signal(sig); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.warnf("send a signal %s to the command: %v", sig, err)
	}
	for _, pid := range pids {
		if err := syscall.Kill(pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
			t.warnf("send a signal %s to a child process %d: %v", sig, pid, err)
		}
	}
}

// killTreeAfterTimeout kills the process tree after kill_after when the command is terminated by timeout.
func (t *terminator) killTreeAfterTimeout() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.finished {
		return
	}
	// Don't list the children of a pid which may be reused by another process.
	if errors.Is(t.cmd.Process.Signal(syscall.Signal(0)), os.ErrProcessDone) {
		return
	}
	fmt.Fprintf(t.stderr, "command is killed because it didn't stop within kill_after: %d seconds\n", seconds(t.timeout.KillAfter))
	t.killTree()
}
