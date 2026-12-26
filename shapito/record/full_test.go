//go:build linux || darwin

package record

import (
	"encoding/json"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// inChild repeats the calling test in a process of its own and is true there.
// The limit holds for the whole process, and go test keeps a log of its own in
// this one: cut off, it would fail the tests now and then.
func inChild(t *testing.T) bool {
	t.Helper()
	const key = "RECORD_TEST_CHILD"
	if os.Getenv(key) != "" {
		return true
	}
	self, err := os.Executable()
	must(t, err)
	cmd := exec.Command(self, "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), key+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Errorf("%v\n%s", err, out)
	}
	return false
}

// withFileLimit runs f while no file can grow beyond size bytes. The system
// then answers a write as it does on a full disk: with a part of it or an error.
func withFileLimit(t *testing.T, size int64, f func()) {
	t.Helper()
	signal.Ignore(syscall.SIGXFSZ)
	defer signal.Reset(syscall.SIGXFSZ)
	var old syscall.Rlimit
	must(t, syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old))
	must(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: uint64(size), Max: old.Max}))
	defer func() { must(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old)) }()
	f()
}

func TestNoSpaceIsReported(t *testing.T) {
	if !inChild(t) {
		return
	}
	rec, run := newRun(t)
	journal := filepath.Join(run.dir, "events.jsonl")
	decisions := filepath.Join(t.TempDir(), "decisions.jsonl")
	for _, op := range []struct {
		name, path string
		write      func() error
	}{
		{"Begin", journal, func() error { return run.Begin(time.Now()) }},
		{"Output", journal, func() error { return run.Output(Program, "text") }},
		{"Decide", decisions, func() error { return rec.Decide(decisions, Decision{Outcome: Closed}) }},
	} {
		t.Run(op.name, func(t *testing.T) {
			// First into an empty file, then into one with history.
			must(t, os.WriteFile(op.path, nil, 0o600))
			for range 2 {
				before := read(t, op.path)
				var err error
				// Shorter than any line. The limit is not counted from the end of
				// the file: macOS does not do so for files opened to append.
				withFileLimit(t, 20, func() { err = op.write() })
				cut := read(t, op.path)
				if !strings.HasPrefix(cut, before) {
					t.Fatalf("history changed: %q", cut)
				}
				if json.Valid([]byte(cut[len(before):])) {
					t.Fatalf("the limit did not work: %q", cut)
				}
				if err == nil {
					t.Error("not recorded, and the caller does not know")
				}
				// Space is back: the next line is readable.
				must(t, op.write())
				after := read(t, op.path)
				if !strings.HasPrefix(after, cut+"\n") {
					t.Fatalf("history changed or the lines ran together: %q", after)
				}
				parseLine(t, after[len(cut)+1:])
			}
		})
	}
}

func TestCreateReportsNoSpaceForAnyFile(t *testing.T) {
	if !inChild(t) {
		return
	}
	big := strings.Repeat("x", 10_000)
	for name, start := range map[string]Start{
		"assignment.json": {Assignment: []byte(big)},
		"grant.json":      {Grant: []byte(big)},
		"brief.md":        {Brief: []byte(big)},
		"run.json":        {Info: Info{Model: big}},
	} {
		rec := recorder(t)
		dir := filepath.Join(t.TempDir(), "run-7")
		var err error
		withFileLimit(t, 5_000, func() { _, err = rec.Create(dir, start) })
		if info, statErr := os.Stat(filepath.Join(dir, name)); statErr == nil && info.Size() > 5_000 {
			t.Fatalf("the limit did not work: %s has %d bytes", name, info.Size())
		}
		if err == nil {
			t.Errorf("%s is cut off, and the caller does not know", name)
		}
	}
}
