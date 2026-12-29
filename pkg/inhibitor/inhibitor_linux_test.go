package inhibitor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// children are the process IDs whose parent is this test, zombies included.
func children(t *testing.T) []string {
	t.Helper()
	stats, err := filepath.Glob("/proc/[0-9]*/stat")
	if err != nil {
		t.Fatal(err)
	}
	var pids []string
	for _, path := range stats {
		data, err := os.ReadFile(path)
		if err != nil {
			continue // ended meanwhile
		}
		stat := string(data)
		fields := strings.Fields(stat[strings.LastIndex(stat, ")")+1:])
		if fields[1] == strconv.Itoa(os.Getpid()) {
			pids = append(pids, filepath.Base(filepath.Dir(path)))
		}
	}
	return pids
}

// inhibits reports whether logind lists a sleep inhibitor held by pid.
func inhibits(t *testing.T, pid string) bool {
	t.Helper()
	out, err := exec.Command("systemd-inhibit", "--list", "--no-pager", "--no-legend").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "frog-cast ") && strings.Contains(line, " "+pid+" ") {
			return strings.Contains(line, "sleep") && strings.Contains(line, "block")
		}
	}
	return false
}

func waitFor(t *testing.T, what string, holds func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !holds(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s; children %v", what, children(t))
		}
	}
}

func TestManyRefreshesHoldOneInhibitorAndLeaveNoChild(t *testing.T) {
	const lease = 2 * time.Second
	i := &Inhibitor{lease: lease}
	refresh := func() {
		for range 500 {
			if err := i.Refresh(); err != nil {
				t.Fatal(err)
			}
		}
	}

	refresh()
	held := children(t)
	if len(held) != 1 {
		t.Fatalf("children after 500 refreshes: %v, want one", held)
	}
	waitFor(t, "sleep is inhibited", func() bool { return inhibits(t, held[0]) })

	// Refreshing carries the same helper past its first lease.
	for end := time.Now().Add(lease * 3 / 2); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		refresh()
	}
	if now := children(t); len(now) != 1 || now[0] != held[0] || !inhibits(t, held[0]) {
		t.Fatalf("helper %v no longer holds the inhibit; children %v", held, now)
	}

	waitFor(t, "the lapsed lease leaves no child", func() bool { return len(children(t)) == 0 })
	if inhibits(t, held[0]) {
		t.Fatal("sleep is still inhibited after the lease")
	}

	// A helper that dies is reaped and replaced.
	refresh()
	killed := i.helper.cmd.Process
	if err := killed.Kill(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a killed helper is reaped", func() bool { return len(children(t)) == 0 })
	refresh()
	waitFor(t, "the replacement inhibits sleep", func() bool {
		now := children(t)
		return len(now) == 1 && now[0] != strconv.Itoa(killed.Pid) && inhibits(t, now[0])
	})
	waitFor(t, "the replacement ends too", func() bool { return len(children(t)) == 0 })
}
