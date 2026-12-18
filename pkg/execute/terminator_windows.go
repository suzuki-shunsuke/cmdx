//go:build windows

package execute

import (
	"context"
	"os/exec"
	"strconv"
	"time"
)

// taskkillTimeout is the timeout of taskkill.
const taskkillTimeout = 10 * time.Second

// terminateTree kills the process tree, because Windows can't send SIGINT.
// kill_after isn't used on Windows.
// It's called with t.mu held.
func (t *terminator) terminateTree() {
	t.killTree()
}

// killTree kills the process tree by taskkill.
// If taskkill fails, it kills only the shell.
// It's called with t.mu held.
func (t *terminator) killTree() {
	pid := strconv.Itoa(t.cmd.Process.Pid)
	// This is called after the context of the command is canceled, so a new context is used.
	ctx, cancel := context.WithTimeout(context.Background(), taskkillTimeout)
	defer cancel()
	if err := exec.CommandContext(ctx, "taskkill", "/T", "/F", "/PID", pid).Run(); err != nil {
		t.warnf("kill the process tree of the command by taskkill: %v", err)
		if err := t.cmd.Process.Kill(); err != nil {
			t.warnf("kill the command: %v", err)
		}
	}
}
