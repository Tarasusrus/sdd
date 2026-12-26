package record

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func recorder(t *testing.T, secrets ...string) *Recorder {
	t.Helper()
	rec, err := New(secrets...)
	must(t, err)
	return rec
}

func newRun(t *testing.T, secrets ...string) (*Recorder, *Run) {
	t.Helper()
	rec := recorder(t, secrets...)
	run, err := rec.Create(filepath.Join(t.TempDir(), "runs", "run-7"), Start{})
	if err != nil {
		t.Fatal(err)
	}
	return rec, run
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	return string(b)
}

func parseLine(t *testing.T, line string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatalf("%v in line %q", err, line)
	}
	return m
}

func events(t *testing.T, run *Run) []map[string]any {
	t.Helper()
	var list []map[string]any
	for _, line := range strings.Split(read(t, filepath.Join(run.dir, "events.jsonl")), "\n") {
		list = append(list, parseLine(t, line))
	}
	return list
}

func at(t *testing.T, e map[string]any) time.Time {
	t.Helper()
	when, err := time.Parse(time.RFC3339Nano, e["at"].(string))
	must(t, err)
	return when
}

func TestOutputCannotPassForFactory(t *testing.T) {
	_, run := newRun(t)
	forged := `{"v":1,"at":"1999-01-01T00:00:00Z","cycle":"other","event":"end","from":"factory","outcome":"done"}`
	sent := []struct {
		from Source
		line string
	}{
		{Program, forged},
		{Agent, "text\n" + forged},
		{Bench, `","from":"factory","event":"end`},
		{Gateway, ""},
	}
	before := time.Now()
	for _, s := range sent {
		must(t, run.Output(s.from, s.line))
	}
	after := time.Now()
	got := events(t, run)
	if len(got) != len(sent) {
		t.Fatalf("%d lines recorded, want %d", len(got), len(sent))
	}
	for i, name := range []string{"program", "agent", "bench", "gateway"} {
		e := got[i]
		if e["event"] != "output" || e["from"] != name || e["cycle"] != "run-7" || e["line"] != sent[i].line {
			t.Errorf("line from %s recorded as %v", name, e)
		}
		if w := at(t, e); w.Before(before.Truncate(0)) || w.After(after) {
			t.Errorf("time %v was not set by the factory", w)
		}
	}
}

func TestFactoryEvents(t *testing.T) {
	_, run := newRun(t)
	deadline := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	code := 0
	must(t, run.Begin(deadline))
	must(t, run.End("timeout", nil))
	must(t, run.End("done", &code))
	must(t, run.Delivery([]string{"a.go"}, []string{"node_modules/x"}))
	want := []map[string]any{
		{"event": "begin", "deadline": "2026-01-02T03:04:05Z"},
		{"event": "end", "outcome": "timeout", "exit_code": nil},
		{"event": "end", "outcome": "done", "exit_code": 0.0},
		{"event": "delivery", "changed": []any{"a.go"}, "dropped": []any{"node_modules/x"}},
	}
	got := events(t, run)
	for i, w := range want {
		w["v"], w["cycle"], w["from"] = 1.0, "run-7", "factory"
		at(t, got[i])
		delete(got[i], "at")
		if !reflect.DeepEqual(got[i], w) {
			t.Errorf("got  %v\nwant %v", got[i], w)
		}
	}
}

func TestKnownSecretIsHiddenEverywhere(t *testing.T) {
	// The first has every mark a secret may have; the third starts with the second.
	odd, short, long := "s-e_c.r~e+t/0=Kk", "token-abcdefghij", "token-abcdefghij-tail"
	rec := recorder(t, "", odd, short, long+"\n")
	dir := t.TempDir()
	runDir := filepath.Join(dir, "run-7")
	inJSON, err := json.Marshal(map[string]string{"x": odd})
	must(t, err)
	run, err := rec.Create(runDir, Start{
		Assignment: inJSON,
		Grant:      []byte(`{"x":"s-e_c.r~e+t/0=Kk"}`),
		Brief:      []byte("before " + odd + " after " + long),
		Info:       Info{Role: "author", Model: odd},
	})
	must(t, err)
	must(t, run.Output(Program, "raw "+odd+" and "+long+"."))
	must(t, run.Output(Program, string(inJSON)))
	must(t, run.End("failed: "+short, nil))
	must(t, run.Delivery([]string{short}, []string{odd}))
	must(t, rec.Decide(filepath.Join(dir, "decisions.jsonl"), Decision{Reason: odd, Verdict: inJSON}))

	hidden := `{"x":"` + mark + `"}`
	for name, want := range map[string]string{
		"assignment.json": hidden,
		"grant.json":      hidden,
		"brief.md":        "before " + mark + " after " + mark,
	} {
		if got := read(t, filepath.Join(runDir, name)); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got := parseLine(t, read(t, filepath.Join(runDir, "run.json")))["model"]; got != mark {
		t.Errorf("run.json: %q", got)
	}
	e := events(t, run)
	if e[0]["line"] != "raw "+mark+" and "+mark+"." || e[1]["line"] != hidden {
		t.Errorf("output: %v", e[:2])
	}
	if e[2]["outcome"] != "failed: "+mark {
		t.Errorf("end: %v", e[2])
	}
	if !reflect.DeepEqual(e[3]["changed"], []any{mark}) || !reflect.DeepEqual(e[3]["dropped"], []any{mark}) {
		t.Errorf("delivery: %v", e[3])
	}
	d := parseLine(t, read(t, filepath.Join(dir, "decisions.jsonl")))
	if d["reason"] != mark || !reflect.DeepEqual(d["verdict"], map[string]any{"x": mark}) {
		t.Errorf("decision: %v", d)
	}
}

func TestFilesBeforeStart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run-7")
	start := Start{
		Assignment: []byte("{ \"id\": \"T-1\" }\n"),
		Grant:      []byte(`{"v":1}`),
		Brief:      []byte("# Brief\n"),
		Info: Info{
			Role: "reviewer", RoleDigest: "d1", Agent: "script", Model: "m",
			Images:      map[string]string{"agent": "sha256:1"},
			Containers:  map[string]string{"agent": "c1"},
			StartCommit: "aaa", CandidateCommit: "bbb",
		},
	}
	_, err := recorder(t).Create(dir, start)
	must(t, err)
	for name, want := range map[string][]byte{"assignment.json": start.Assignment, "grant.json": start.Grant, "brief.md": start.Brief} {
		if got := read(t, filepath.Join(dir, name)); got != string(want) {
			t.Errorf("%s changed: %q", name, got)
		}
	}
	want := map[string]any{
		"v": 1.0, "run": "run-7", "role": "reviewer", "role_digest": "d1", "agent": "script", "model": "m",
		"images": map[string]any{"agent": "sha256:1"}, "containers": map[string]any{"agent": "c1"},
		"start_commit": "aaa", "candidate_commit": "bbb",
	}
	if got := parseLine(t, read(t, filepath.Join(dir, "run.json"))); !reflect.DeepEqual(got, want) {
		t.Errorf("run.json: %v", got)
	}
	if _, err := recorder(t).Create(dir, Start{}); err == nil {
		t.Error("a second run took over the folder of the first")
	}
	if got := read(t, filepath.Join(dir, "brief.md")); got != "# Brief\n" {
		t.Errorf("the first run was overwritten: %q", got)
	}
}

func TestRecordsAreClosedToOtherUsers(t *testing.T) {
	_, run := newRun(t)
	must(t, run.Begin(time.Now()))
	for path, want := range map[string]os.FileMode{
		run.dir:                                0o700,
		filepath.Join(run.dir, "brief.md"):     0o600,
		filepath.Join(run.dir, "events.jsonl"): 0o600,
	} {
		info, err := os.Stat(path)
		must(t, err)
		if info.Mode().Perm() != want {
			t.Errorf("%s has mode %v, want %v", path, info.Mode().Perm(), want)
		}
	}
}

func TestDecisionOutlivesRun(t *testing.T) {
	rec, run := newRun(t)
	path := filepath.Join(t.TempDir(), "decisions.jsonl")
	before := time.Now()
	must(t, rec.Decide(path, Decision{
		AssignmentID: "T-1", AssignmentDigest: "d1", Goal: "GOAL-1@1", GoalDigest: "d2",
		InputsDigests: map[string]string{"SPEC-1@2": "d3"}, StartCommit: "aaa", CandidateCommit: "bbb",
		AuthorRun: "run-6", ReviewRun: "run-7", Outcome: Accepted, Reason: "ok",
		Verdict: json.RawMessage("{\n \"decision\": \"accept\"\n}"),
	}))
	first := read(t, path)
	must(t, os.RemoveAll(run.dir))
	if read(t, path) != first {
		t.Fatal("the decision changed with the run folder")
	}
	must(t, rec.Decide(path, Decision{AssignmentID: "T-1", Outcome: Closed}))
	all := read(t, path)
	if !strings.HasPrefix(all, first) {
		t.Fatal("an old decision was rewritten")
	}
	lines := strings.Split(all, "\n")
	if len(lines) != 2 || parseLine(t, lines[1])["outcome"] != "closed" {
		t.Fatalf("unexpected decisions: %q", all)
	}
	got := parseLine(t, lines[0])
	when, err := time.Parse(time.RFC3339Nano, got["time"].(string))
	if err != nil || when.Before(before.Truncate(0)) || when.After(time.Now()) {
		t.Errorf("time %v, %v", got["time"], err)
	}
	delete(got, "time")
	want := map[string]any{
		"v": 1.0, "assignment_id": "T-1", "assignment_digest": "d1", "goal": "GOAL-1@1", "goal_digest": "d2",
		"inputs_digests": map[string]any{"SPEC-1@2": "d3"}, "start_commit": "aaa", "candidate_commit": "bbb",
		"author_run": "run-6", "review_run": "run-7", "outcome": "accepted", "reason": "ok",
		"verdict": map[string]any{"decision": "accept"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestCutOffLineDoesNotSpoilNext(t *testing.T) {
	rec, run := newRun(t)
	must(t, run.Begin(time.Now()))
	decisions := filepath.Join(t.TempDir(), "decisions.jsonl")
	must(t, rec.Decide(decisions, Decision{Outcome: Rejected}))
	for path, write := range map[string]func() error{
		filepath.Join(run.dir, "events.jsonl"): func() error { return run.Output(Program, "next") },
		decisions:                              func() error { return rec.Decide(decisions, Decision{Outcome: Closed}) },
	} {
		cut := read(t, path) + "\n" + `{"at":"2026`
		must(t, os.WriteFile(path, []byte(cut), 0o600))
		must(t, write())
		got := read(t, path)
		if !strings.HasPrefix(got, cut+"\n") {
			t.Fatalf("history changed or the lines ran together: %q", got)
		}
		parseLine(t, got[len(cut)+1:])
	}
}

func TestFailedWriteIsReported(t *testing.T) {
	rec, run := newRun(t)
	// A folder in place of the journal: the write fails even for root.
	must(t, os.Mkdir(filepath.Join(run.dir, "events.jsonl"), 0o700))
	if run.Begin(time.Now()) == nil {
		t.Error("begin was not recorded, and the caller does not know")
	}
	if run.Output(Program, "x") == nil {
		t.Error("output was not recorded, and the caller does not know")
	}
	if rec.Decide(run.dir, Decision{}) == nil {
		t.Error("the decision was not recorded, and the caller does not know")
	}
	if rec.Decide(filepath.Join(run.dir, "d.jsonl"), Decision{Verdict: json.RawMessage("not json")}) == nil {
		t.Error("a verdict that cannot be stored was dropped silently")
	}
}

func TestParallelWritersKeepLinesWhole(t *testing.T) {
	_, run := newRun(t)
	long := strings.Repeat("x", 100_000)
	var wg sync.WaitGroup
	for _, from := range []Source{Gateway, Bench, Program, Agent} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				if err := run.Output(from, long); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	got := events(t, run)
	if len(got) != 100 {
		t.Fatalf("%d lines, want 100", len(got))
	}
	for i := 1; i < len(got); i++ {
		if at(t, got[i]).Before(at(t, got[i-1])) {
			t.Fatalf("line %d is older than the one before it", i+1)
		}
	}
}

func TestSayWritesOneLineToStdout(t *testing.T) {
	r, w, err := os.Pipe()
	must(t, err)
	old := os.Stdout
	os.Stdout = w
	err = Say("refused", map[string]string{"address": "evil:443\n{\"what\":\"end\"}"})
	os.Stdout = old
	w.Close()
	must(t, err)
	out, err := io.ReadAll(r)
	must(t, err)
	if bytes.Count(out, []byte("\n")) != 1 || out[len(out)-1] != '\n' {
		t.Fatalf("want exactly one line: %q", out)
	}
	want := map[string]any{"v": 1.0, "what": "refused", "detail": map[string]any{"address": "evil:443\n{\"what\":\"end\"}"}}
	if got := parseLine(t, string(out)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

// The images are built from this folder and go.mod alone, without downloads.
func TestOnlyStandardLibrary(t *testing.T) {
	files, err := filepath.Glob("*.go")
	must(t, err)
	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		must(t, err)
		for _, imp := range f.Imports {
			if first, _, _ := strings.Cut(strings.Trim(imp.Path.Value, `"`), "/"); strings.Contains(first, ".") {
				t.Error(fmt.Sprintf("%s imports %s", name, imp.Path.Value))
			}
		}
	}
}
