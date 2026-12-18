package execute

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/suzuki-shunsuke/go-error-with-exit-code/ecerror"
)

// errTimeout is returned when the command is terminated by timeout.
var errTimeout = errors.New("the command was terminated by timeout")

// noWaitDelay is set to Cmd.WaitDelay so that os/exec never kills the shell by itself.
// kill_after is handled by terminator instead.
const noWaitDelay = 1000 * time.Hour

type Executor struct{}

func New() *Executor {
	return &Executor{}
}

type Params struct {
	Shell      []string
	Script     string
	WorkingDir string
	Envs       []string
	Quiet      bool
	DryRun     bool
	Timeout    *Timeout
}

type Timeout struct {
	Duration  time.Duration
	KillAfter time.Duration
}

func (exc *Executor) Run(ctx context.Context, params *Params) error {
	shell := params.Shell
	if len(shell) == 0 {
		// Try to use bash with safer options, fall back to sh if bash isn't available
		if _, err := exec.LookPath("bash"); err != nil {
			shell = []string{"sh", "-c"}
		} else {
			// Use bash with safer options by default
			shell = []string{"bash", "-euo", "pipefail", "-c"}
		}
	}

	// The timeout context must be created before exec.CommandContext so that the command is canceled by timeout.
	if params.Timeout.Duration > 0 {
		c, cancel := context.WithTimeout(ctx, params.Timeout.Duration)
		defer cancel()
		ctx = c
	}

	cmd := exec.CommandContext(ctx, shell[0], append(shell[1:], params.Script)...) //nolint:gosec
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Dir = params.WorkingDir

	cmd.Env = append(os.Environ(), params.Envs...)
	if !params.Quiet {
		fmt.Fprintln(os.Stderr, "+ "+params.Script)
	}
	if params.DryRun {
		return nil
	}

	term := &terminator{
		cmd:     cmd,
		timeout: params.Timeout,
		stderr:  os.Stderr,
	}
	cmd.Cancel = func() error {
		return term.cancel(ctx)
	}
	cmd.WaitDelay = noWaitDelay

	err := cmd.Run()
	if term.finish() {
		return ecerror.Wrap(errTimeout, 1)
	}
	if err != nil {
		return ecerror.Wrap(err, cmd.ProcessState.ExitCode())
	}
	return nil
}
