//go:build unix

package execute

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/suzuki-shunsuke/go-error-with-exit-code/ecerror"
)

// maxElapsed is the upper bound of the time a test command may take.
// Commands sleep 30 seconds, so a command which isn't stopped exceeds it.
const maxElapsed = 10 * time.Second

func runWithTimeout(ctx context.Context, t *testing.T, script string, duration, killAfter time.Duration) (time.Duration, error) {
	t.Helper()
	start := time.Now()
	err := New().Run(ctx, &Params{
		Shell:  []string{"bash", "-c"},
		Script: script,
		Quiet:  true,
		Timeout: &Timeout{
			Duration:  duration,
			KillAfter: killAfter,
		},
	})
	return time.Since(start), err
}

func TestExecutor_Run_timeout(t *testing.T) {
	t.Parallel()
	data := []struct {
		title     string
		script    string
		killAfter time.Duration
	}{
		{
			title:  "multiple commands",
			script: "sleep 30; echo after",
		},
		{
			title:  "pipe",
			script: "sleep 30 | cat; echo after",
		},
		{
			title:     "SIGINT is ignored",
			script:    "trap '' INT; sleep 30; echo after",
			killAfter: time.Second,
		},
		{
			title:  "the shell exits with 0 after SIGINT",
			script: "trap 'exit 0' INT; sleep 30",
		},
	}
	for _, d := range data {
		t.Run(d.title, func(t *testing.T) {
			t.Parallel()
			elapsed, err := runWithTimeout(t.Context(), t, d.script, time.Second, d.killAfter)
			assert.Less(t, elapsed, maxElapsed)
			require.ErrorIs(t, err, errTimeout)
			assert.Equal(t, 1, ecerror.GetExitCode(err))
		})
	}
}

func TestExecutor_Run_noTimeout(t *testing.T) {
	t.Parallel()
	_, err := runWithTimeout(t.Context(), t, "exit 3", 10*time.Second, 0)
	require.Error(t, err)
	require.NotErrorIs(t, err, errTimeout)
	assert.Equal(t, 3, ecerror.GetExitCode(err))
}

// processGone returns true if the process doesn't exist or is a zombie.
// The state is read from /proc on Linux, so it works even if ps isn't installed.
func processGone(pid int) bool {
	if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
		return true
	}
	if b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		// The first field after comm is the state.
		_, rest, ok := strings.CutLast(string(b), ")")
		fields := strings.Fields(rest)
		return ok && len(fields) > 0 && fields[0] == "Z"
	}
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec,noctx
	if err != nil {
		// ps exits with non-zero if the process doesn't exist.
		// Other errors (e.g. ps isn't found) mean the state is unknown, so the process isn't treated as gone.
		var exitErr *exec.ExitError
		return errors.As(err, &exitErr)
	}
	return strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}

func TestExecutor_Run_timeoutKillsChildren(t *testing.T) {
	t.Parallel()
	pidFile := filepath.Join(t.TempDir(), "pid")
	// The child ignores SIGINT because the trap is inherited, so it's stopped only by SIGKILL.
	script := "trap '' INT; sh -c 'echo $$ > " + pidFile + "; exec sleep 30'; echo after"
	elapsed, err := runWithTimeout(t.Context(), t, script, time.Second, time.Second)
	assert.Less(t, elapsed, maxElapsed)
	require.ErrorIs(t, err, errTimeout)

	b, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	require.NoError(t, err)
	assert.Eventually(t, func() bool {
		return processGone(pid)
	}, 5*time.Second, 100*time.Millisecond, "the child process %d is left", pid)
}

func TestExecutor_Run_canceled(t *testing.T) {
	t.Parallel()
	// The context is canceled as when cmdx receives SIGINT (e.g. Ctrl+C), not by timeout.
	// In that case only the shell is signaled and killed after kill_after.
	ctx, cancel := context.WithCancel(t.Context())
	timer := time.AfterFunc(time.Second, cancel)
	t.Cleanup(func() {
		timer.Stop()
		cancel()
	})
	// sleep is short because it's left after the shell is killed.
	elapsed, err := runWithTimeout(ctx, t, "trap '' INT; sleep 3; echo after", 30*time.Second, time.Second)
	assert.Less(t, elapsed, maxElapsed)
	require.Error(t, err)
	require.NotErrorIs(t, err, errTimeout)
	// The shell is killed by SIGKILL, so the exit code is -1 as before.
	assert.Equal(t, -1, ecerror.GetExitCode(err))
}
