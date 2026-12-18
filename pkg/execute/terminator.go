package execute

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// terminator stops the command when the context is canceled.
// If the context is canceled by timeout, terminator signals the whole process tree of the command.
// Otherwise (e.g. Ctrl+C), it sends SIGINT to the shell only, and kills the shell after kill_after.
type terminator struct {
	cmd     *exec.Cmd
	timeout *Timeout
	stderr  io.Writer

	// mu serializes cancel, the kill_after timer callback, and finish.
	mu       sync.Mutex
	finished bool
	timedOut bool
	timer    *time.Timer
}

// seconds returns d in whole seconds for messages.
func seconds(d time.Duration) int64 {
	return int64(d / time.Second)
}

// cancel is set to exec.Cmd.Cancel.
func (t *terminator) cancel(ctx context.Context) error {
	// The deadline and the end of the script can happen at almost the same time.
	// If the shell has already exited, don't treat the task as timed out.
	if errors.Is(t.cmd.Process.Signal(syscall.Signal(0)), os.ErrProcessDone) {
		return os.ErrProcessDone
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.timedOut = true
		fmt.Fprintf(t.stderr, "command is terminated by timeout: %d seconds\n", seconds(t.timeout.Duration))
		// ctx is already canceled, so it isn't passed to commands run to terminate the process tree.
		t.terminateTree() //nolint:contextcheck,nolintlint // contextcheck reports it only on some OSes
		return nil
	}
	// The context is canceled by a signal to cmdx (e.g. Ctrl+C).
	// Keep the behaviour: send SIGINT to the shell and kill the shell after kill_after.
	err := t.cmd.Process.Signal(os.Interrupt)
	if errors.Is(err, os.ErrProcessDone) {
		return err //nolint:wrapcheck
	}
	if t.timeout.KillAfter > 0 {
		t.timer = time.AfterFunc(t.timeout.KillAfter, t.killShell)
	}
	return err //nolint:wrapcheck
}

// killShell kills the shell after kill_after when the context is canceled by a signal to cmdx.
func (t *terminator) killShell() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.finished {
		return
	}
	_ = t.cmd.Process.Kill()
}

// finish is called after the command exits.
// It stops the kill_after timer and returns true if the command was terminated by timeout.
func (t *terminator) finish() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finished = true
	if t.timer != nil {
		t.timer.Stop()
	}
	return t.timedOut
}

func (t *terminator) warnf(format string, a ...any) {
	fmt.Fprintf(t.stderr, "[WARN] "+format+"\n", a...)
}
