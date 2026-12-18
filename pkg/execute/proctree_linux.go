//go:build linux

package execute

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// listDescendants lists the descendants of root by reading /proc,
// so that it works even if ps isn't installed (e.g. in a slim container).
func listDescendants(root int) ([]int, error) {
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("read /proc: %w", err)
	}
	entries := make([]procEntry, 0, len(dirs))
	for _, dir := range dirs {
		pid, err := strconv.Atoi(dir.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", dir.Name(), "stat"))
		if err != nil {
			// The process may have exited.
			continue
		}
		ppid, err := parseProcStatPPID(string(b))
		if err != nil {
			continue
		}
		entries = append(entries, procEntry{pid: pid, ppid: ppid})
	}
	return descendants(root, entries), nil
}
