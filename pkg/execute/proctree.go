package execute

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// procEntry is a pair of a process id and its parent process id.
type procEntry struct {
	pid  int
	ppid int
}

// descendants returns the descendants of root in breadth-first order, so parents come before children.
func descendants(root int, entries []procEntry) []int {
	children := map[int][]int{}
	for _, e := range entries {
		children[e.ppid] = append(children[e.ppid], e.pid)
	}
	var pids []int
	visited := map[int]struct{}{root: {}}
	queue := []int{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, c := range children[p] {
			if _, ok := visited[c]; ok {
				continue
			}
			visited[c] = struct{}{}
			pids = append(pids, c)
			queue = append(queue, c)
		}
	}
	return pids
}

// parsePS parses the output of `ps -A -o pid= -o ppid=`.
func parsePS(out string) ([]procEntry, error) {
	var entries []procEntry
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 { //nolint:mnd
			return nil, fmt.Errorf("unexpected line of ps: %q", line)
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, fmt.Errorf("parse a pid of ps: %w", err)
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, fmt.Errorf("parse a ppid of ps: %w", err)
		}
		entries = append(entries, procEntry{pid: pid, ppid: ppid})
	}
	return entries, nil
}

// parseProcStatPPID returns the parent process id from the content of /proc/<pid>/stat.
// The second field (comm) is enclosed in parentheses and can contain spaces and parentheses,
// so the fields after the last ")" are parsed.
func parseProcStatPPID(stat string) (int, error) {
	_, rest, ok := strings.CutLast(stat, ")")
	if !ok {
		return 0, errors.New("the format of /proc/<pid>/stat is unexpected: ) isn't found")
	}
	// The fields after comm are: state ppid ...
	fields := strings.Fields(rest)
	if len(fields) < 2 { //nolint:mnd
		return 0, errors.New("the format of /proc/<pid>/stat is unexpected: ppid isn't found")
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0, fmt.Errorf("parse ppid in /proc/<pid>/stat: %w", err)
	}
	return ppid, nil
}
