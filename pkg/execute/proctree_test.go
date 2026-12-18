package execute

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_descendants(t *testing.T) {
	t.Parallel()
	entries := []procEntry{
		{pid: 1, ppid: 0},
		{pid: 10, ppid: 1},
		{pid: 11, ppid: 10},
		{pid: 12, ppid: 10},
		{pid: 13, ppid: 11},
		{pid: 20, ppid: 1},
	}
	assert.Equal(t, []int{11, 12, 13}, descendants(10, entries))
	assert.Empty(t, descendants(20, entries))
	assert.Empty(t, descendants(99, entries))
}

func Test_parsePS(t *testing.T) {
	t.Parallel()
	data := []struct {
		title string
		out   string
		exp   []procEntry
		isErr bool
	}{
		{
			title: "ps output",
			out:   "    1     0\n  100     1\n  101   100\n\n",
			exp:   []procEntry{{pid: 1, ppid: 0}, {pid: 100, ppid: 1}, {pid: 101, ppid: 100}},
		},
		{
			title: "empty",
			out:   "",
		},
		{
			title: "unexpected fields",
			out:   "1 0 foo\n",
			isErr: true,
		},
		{
			title: "pid isn't a number",
			out:   "a 0\n",
			isErr: true,
		},
	}
	for _, d := range data {
		t.Run(d.title, func(t *testing.T) {
			t.Parallel()
			entries, err := parsePS(d.out)
			if d.isErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, d.exp, entries)
		})
	}
}

func Test_parseProcStatPPID(t *testing.T) {
	t.Parallel()
	data := []struct {
		title string
		stat  string
		exp   int
		isErr bool
	}{
		{
			title: "stat",
			stat:  "1234 (sleep) S 1200 1234 1200 0 -1 4194304",
			exp:   1200,
		},
		{
			title: "comm contains spaces and parentheses",
			stat:  "1234 (a) b (c) S 1201 1234 1200 0 -1 4194304",
			exp:   1201,
		},
		{
			title: "no parenthesis",
			stat:  "1234 sleep S 1200",
			isErr: true,
		},
		{
			title: "no ppid",
			stat:  "1234 (sleep) S",
			isErr: true,
		},
		{
			title: "ppid isn't a number",
			stat:  "1234 (sleep) S x",
			isErr: true,
		},
	}
	for _, d := range data {
		t.Run(d.title, func(t *testing.T) {
			t.Parallel()
			ppid, err := parseProcStatPPID(d.stat)
			if d.isErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, d.exp, ppid)
		})
	}
}

func Test_seconds(t *testing.T) {
	t.Parallel()
	assert.Equal(t, int64(2), seconds(2*time.Second))
	assert.Equal(t, int64(36000), seconds(36000*time.Second))
	assert.Equal(t, int64(0), seconds(0))
}
