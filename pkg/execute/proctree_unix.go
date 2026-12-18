//go:build unix && !linux

package execute

import (
	"context"
	"fmt"
	"os/exec"
	"time"
)

// psTimeout is the timeout of ps.
const psTimeout = 10 * time.Second

// listDescendants lists the descendants of root by ps.
func listDescendants(root int) ([]int, error) {
	// This is called after the context of the command is canceled, so a new context is used.
	ctx, cancel := context.WithTimeout(context.Background(), psTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "pid=", "-o", "ppid=").Output()
	if err != nil {
		return nil, fmt.Errorf("run ps: %w", err)
	}
	entries, err := parsePS(string(out))
	if err != nil {
		return nil, err
	}
	return descendants(root, entries), nil
}
