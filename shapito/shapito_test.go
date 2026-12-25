package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodSpec = "### REQ-1 Works\nProblem: it does not\n- AC-1.1 WHEN a THEN b SHALL c. Check: run it\n## Limits\nx\n"

type env struct {
	*testing.T
	dir string
}

func setup(t *testing.T) env {
	e := env{t, t.TempDir()}
	e.ok("init")
	return e
}

func (e env) ok(args ...string) {
	e.Helper()
	if err := run(args, e.dir); err != nil {
		e.Fatalf("%v: %v", args, err)
	}
}

func (e env) fails(want string, args ...string) {
	e.Helper()
	err := run(args, e.dir)
	if err == nil || !strings.Contains(err.Error(), want) {
		e.Fatalf("%v: want error with %q, got %v", args, want, err)
	}
}

func (e env) read(path string) string {
	e.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, path))
	if err != nil {
		e.Fatal(err)
	}
	return string(b)
}

func (e env) write(path, text string) {
	e.Helper()
	if err := os.WriteFile(filepath.Join(e.dir, path), []byte(text), 0o644); err != nil {
		e.Fatal(err)
	}
}

func (e env) state(path string) (string, *Doc) {
	e.Helper()
	p, err := openProject(e.dir)
	if err != nil {
		e.Fatal(err)
	}
	defer p.close()
	list, _ := p.docs()
	for _, d := range list {
		if d.Path == path {
			return p.state(d), d
		}
	}
	e.Fatalf("no document at %s", path)
	return "", nil
}

func (e env) want(path, state string) {
	e.Helper()
	if got, _ := e.state(path); got != state {
		e.Fatalf("%s is %s, want %s", path, got, state)
	}
}

// doc creates a document and releases its text as revision 2.
func (e env) doc(kind, work, path, from, body string) string {
	e.Helper()
	e.ok("new", "-kind", kind, "-work", work, "-path", path, "-from", from)
	_, d := e.state(path)
	e.write(path, e.read(path)+body)
	e.ok("revise", d.ID, "-base", "1")
	return d.ID
}

func (e env) goal() string {
	id := e.doc("goal", "w", "goal.md", "", "## Problem\nx\n## Outcome\nx\n## Boundaries\nx\n## Out of scope\nx\n## Assumptions\nx\n")
	e.ok("check", id)
	e.ok("approve", id, "-rev", "2", "-as", "owner")
	return id
}

func TestWholePath(t *testing.T) {
	e := setup(t)
	c := e.doc("context", "w", "context.md", "", "## Decided\nx\n## Rejected\nx\n## Direction\nx\n## Open\nx\n## Sources\nx\n")
	g := e.doc("goal", "w", "goal.md", c+"@2", "## Problem\nx\n## Outcome\nx\n## Boundaries\nx\n## Out of scope\nx\n## Assumptions\nx\n")
	e.ok("check")
	e.want("context.md", "accepted")
	e.want("goal.md", "waiting")
	e.fails("goal", "ready", "w")
	e.ok("approve", g, "-rev", "2", "-as", "owner")
	e.doc("spec", "w", "spec.md", g+"@2", goodSpec)
	e.ok("check")
	e.ok("ready", "w")
}

func TestPassportFieldsAreRestored(t *testing.T) {
	e := setup(t)
	e.goal()
	want := e.read("goal.md")
	e.write("goal.md", strings.Replace(want, "work_id: w", "work_id: other", 1))
	e.ok("check")
	if got := e.read("goal.md"); got != want {
		t.Fatalf("passport was not restored:\n%s", got)
	}
}

func TestApprovalDoesNotMoveToOtherText(t *testing.T) {
	e := setup(t)
	id := e.goal()
	e.want("goal.md", "accepted")
	e.write("goal.md", e.read("goal.md")+"more\n")
	e.want("goal.md", "draft")
	e.fails("draft", "approve", id, "-rev", "2", "-as", "owner")
	e.ok("revise", id, "-base", "2")
	e.want("goal.md", "unchecked")
}

func TestEditNeedsCurrentBase(t *testing.T) {
	e := setup(t)
	id := e.goal()
	e.write("goal.md", e.read("goal.md")+"more\n")
	e.fails("started from revision 1", "revise", id, "-base", "1")
	e.fails("started from revision 0", "revise", id)
}

func TestAuthorCannotDecide(t *testing.T) {
	e := setup(t)
	id := e.doc("goal", "w", "goal.md", "", "## Problem\nx\n## Outcome\nx\n## Boundaries\nx\n## Out of scope\nx\n## Assumptions\nx\n")
	e.ok("check")
	e.fails("cannot decide", "approve", id, "-rev", "2", "-as", "agent")
	e.fails("belongs to the tool", "approve", id, "-rev", "2", "-as", "shapito")
}

func TestSharedDocumentNeedsApprovedChange(t *testing.T) {
	e := setup(t)
	id := e.doc("spec", "project", "shared.md", "", goodSpec)
	e.ok("check")
	e.ok("approve", id, "-rev", "2", "-as", "owner")
	g := e.goal()
	c := e.doc("spec", "w", "change.md", g+"@2,"+id+"@2", goodSpec)
	e.ok("check")
	e.want("change.md", "waiting")
	e.write("shared.md", e.read("shared.md")+"more\n")
	e.fails("shared", "revise", id, "-base", "2")
	e.fails("not approved", "revise", id, "-base", "2", "-change", c)
	e.ok("approve", c, "-rev", "2", "-as", "reviewer")
	e.ok("revise", id, "-base", "2", "-change", c)
	e.want("change.md", "accepted")
	e.write("shared.md", e.read("shared.md")+"again\n")
	e.fails("not written against", "revise", id, "-base", "3", "-change", c)
}

func TestJournalHistoryCannotChange(t *testing.T) {
	e := setup(t)
	e.goal()
	j := ".sdd/journal.jsonl"
	good := e.read(j)
	e.write(j, strings.Replace(good, `"actor":"owner"`, `"actor":"mallory"`, 1))
	e.fails("damaged", "status")
	e.write(j, good+`{"time":"2026`)
	e.ok("status")
	if e.read(j) != good {
		t.Fatal("cut-off line was not dropped")
	}
}

func TestStoredTextCannotBeSwapped(t *testing.T) {
	e := setup(t)
	id := e.goal()
	_, d := e.state("goal.md")
	e.write(".sdd/objects/"+d.Content, "## Problem\nother\n## Outcome\nx\n## Boundaries\nx\n## Out of scope\nx\n## Assumptions\nx\n")
	e.fails("problems", "check", id)
}

func TestNewGoalRevisionMakesSpecStale(t *testing.T) {
	e := setup(t)
	g := e.goal()
	e.doc("spec", "w", "spec.md", g+"@2", goodSpec)
	e.ok("check")
	e.want("spec.md", "accepted")
	e.write("goal.md", e.read("goal.md")+"more\n")
	e.ok("revise", g, "-base", "2")
	e.want("spec.md", "stale")
}

func TestSecondCheckAddsNothing(t *testing.T) {
	e := setup(t)
	e.goal()
	before := e.read(".sdd/journal.jsonl")
	e.ok("check")
	if e.read(".sdd/journal.jsonl") != before {
		t.Fatal("a check without changes wrote to the journal")
	}
}

func TestRequirementRules(t *testing.T) {
	if n := checkText("spec", goodSpec); len(n) != 0 {
		t.Fatal(n)
	}
	for name, text := range map[string]string{
		"no acceptance": "### REQ-1 A\nProblem: x\n",
		"which problem": "### REQ-1 A\n- AC-1.1 x Check: y\n",
		"how to check":  "### REQ-1 A\nProblem: x\n- AC-1.1 x\n",
		"used twice":    goodSpec + goodSpec,
		"not under":     "### REQ-1 A\nProblem: x\n- AC-2.1 x Check: y\n",
		"no requirem":   "words\n",
		"* AC-1.2":      goodSpec + "* AC-1.2 no check\n",
		"### REQ-X":     goodSpec + "### REQ-X nothing\n",
		"empty section": "### REQ-1 A\n## Limits\n## More\nx\n",
	} {
		if n := strings.Join(checkText("spec", text), "\n"); !strings.Contains(n, name) {
			t.Errorf("%s: got %q", name, n)
		}
	}
}

func TestDeciderMustBeNamed(t *testing.T) {
	e := setup(t)
	id := e.doc("goal", "w", "goal.md", "", "x\n")
	e.fails("who decides", "approve", id, "-rev", "2")
}

func TestLostPassportIsRebuilt(t *testing.T) {
	e := setup(t)
	id := e.goal()
	e.write("goal.md", "## Problem\nnew text\n")
	e.ok("revise", id, "-base", "2")
	if got := e.read("goal.md"); !strings.Contains(got, "id: "+id+"\n") || !strings.HasSuffix(got, "new text\n") {
		t.Fatalf("unexpected file:\n%s", got)
	}
}

func TestTextOfAnotherDocumentIsRefused(t *testing.T) {
	e := setup(t)
	id := e.goal()
	e.doc("report", "w", "report.md", "", "x\n")
	e.write("goal.md", e.read("report.md"))
	e.fails("holds the content of", "revise", id, "-base", "2")
}

func TestFailedNewLeavesNoTrace(t *testing.T) {
	e := setup(t)
	e.write("notes", "a file")
	e.fails("", "new", "-kind", "goal", "-work", "w", "-path", "notes/x.md")
	if j := e.read(".sdd/journal.jsonl"); j != "" {
		t.Fatalf("journal is not clean: %s", j)
	}
}

func TestPathIsRelativeToCurrentFolder(t *testing.T) {
	e := setup(t)
	if err := os.Mkdir(filepath.Join(e.dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"new", "-kind", "goal", "-work", "w", "-path", "x.md"}, filepath.Join(e.dir, "sub")); err != nil {
		t.Fatal(err)
	}
	e.read("sub/x.md")
	e.fails("inside the project", "new", "-kind", "goal", "-work", "w", "-path", "../out.md")
}

func TestReadyNeedsAcceptedInputs(t *testing.T) {
	e := setup(t)
	s := e.doc("spec", "project", "shared.md", "", goodSpec)
	g := e.goal()
	e.doc("context", "w", "context.md", "", "## Decided\nx\n## Rejected\nx\n## Direction\nx\n## Open\nx\n## Sources\nx\n")
	c := e.doc("spec", "w", "spec.md", g+"@2,"+s+"@2", goodSpec)
	e.ok("check")
	e.ok("approve", c, "-rev", "2", "-as", "reviewer")
	e.fails("relies on", "ready", "w")
	e.ok("approve", s, "-rev", "2", "-as", "owner")
	e.ok("ready", "w")
	e.ok("reject", s, "-rev", "2", "-as", "owner", "-reason", "no")
	e.fails("relies on", "ready", "w")
}

func TestInvalidTextIsRefused(t *testing.T) {
	e := setup(t)
	id := e.goal()
	e.fails("UTF-8", "reject", id, "-rev", "2", "-as", "owner", "-reason", "\xff")
	e.ok("status")
}

func TestDamagedPassportIsNotGuessed(t *testing.T) {
	e := setup(t)
	id := e.goal()
	bad := strings.Replace(e.read("goal.md"), "derived_from: []", "derived_from:\n  - X@1", 1)
	e.write("goal.md", bad)
	e.fails("fix it by hand", "revise", id, "-base", "2")
	if e.read("goal.md") != bad {
		t.Fatal("the author's edit was overwritten")
	}
}

func TestWindowsLineEndings(t *testing.T) {
	e := setup(t)
	e.goal()
	want := e.read("goal.md")
	e.write("goal.md", strings.ReplaceAll(want, "\n", "\r\n"))
	e.ok("check")
	if e.read("goal.md") != want {
		t.Fatal("line endings changed the document")
	}
}

func TestGoalWithoutBoundariesIsNotOfferedForApproval(t *testing.T) {
	e := setup(t)
	id := e.doc("goal", "w", "goal.md", "", "## Problem\nx\n## Outcome\nx\n## Out of scope\nx\n## Assumptions\nx\n")
	e.fails("problems", "check", id)
	e.fails("failed", "approve", id, "-rev", "2", "-as", "owner")
}
