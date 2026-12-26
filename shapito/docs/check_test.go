package docs

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const goodSpec = "### REQ-1 Works\nProblem: it does not\n- AC-1.1 WHEN a THEN b SHALL c. Check: run it\n## Limits\nx\n"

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

func open(t *testing.T) *Project {
	t.Helper()
	dir := t.TempDir()
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	p, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// release creates a report and records its text as revision 2.
func release(t *testing.T, p *Project, path string, from []string) *Doc {
	t.Helper()
	d, err := p.Create("report", "w", path, from, "agent")
	if err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(p.root, path)
	if err := os.WriteFile(full, append(read(t, full), "text\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if d, err = p.Revise(d.ID, 1, "", "agent"); err != nil {
		t.Fatal(err)
	}
	return d
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Mistake: fields changed in the caller's copy reach the file or the journal.
func TestCheckIgnoresFieldsOfTheCopy(t *testing.T) {
	for name, change := range map[string]func(d *Doc){
		"kind":         func(d *Doc) { d.Kind = "goal" },
		"work":         func(d *Doc) { d.WorkID = "project" },
		"revision":     func(d *Doc) { d.Rev = 7 },
		"created":      func(d *Doc) { d.Created = "2001-01-01T00:00:00Z" },
		"path":         func(d *Doc) { d.Path = "input.md" },
		"derived_from": func(d *Doc) { d.From = nil },
		"one input":    func(d *Doc) { d.From[0] = "REPORT-X@1" },
	} {
		t.Run(name, func(t *testing.T) {
			p := open(t)
			in := release(t, p, "input.md", nil)
			id := release(t, p, "x.md", []string{in.ID + "@2"}).ID
			file, input := read(t, filepath.Join(p.root, "x.md")), read(t, filepath.Join(p.root, "input.md"))
			journal := len(p.events)

			d, err := p.Doc(id)
			if err != nil {
				t.Fatal(err)
			}
			change(d)
			if s := p.State(d); s != "unchecked" {
				t.Errorf("state is %s, want unchecked", s)
			}
			if notes, err := p.Check(d); err != nil || len(notes) != 0 {
				t.Errorf("check: %q, %v", notes, err)
			}
			if got := read(t, filepath.Join(p.root, "x.md")); string(got) != string(file) {
				t.Errorf("the file has changed:\n%s", got)
			}
			if got := read(t, filepath.Join(p.root, "input.md")); string(got) != string(input) {
				t.Errorf("the other file has changed:\n%s", got)
			}
			// Loaded again: the lines on disk matter, not the events in memory.
			saved := &Project{root: p.root}
			if err := saved.load(); err != nil {
				t.Fatal(err)
			}
			added := saved.events[journal:]
			if len(added) != 2 || added[0].Type != "checked" || added[1].Type != "decided" {
				t.Fatalf("want checked and decided, got %+v", added)
			}
			for _, e := range added {
				if e.ID != id || e.WorkID != "w" || e.Rev != 2 || e.Content != digest([]byte("text\n")) || !*e.OK {
					t.Errorf("wrong event: %+v", e)
				}
			}
		})
	}
}

// Mistake: Create and Revise return a half-filled document, and Check and State
// take its file for an unrecorded edit.
func TestReturnedDocIsReadyForUse(t *testing.T) {
	p := open(t)
	same := func(d *Doc, state, note string) {
		t.Helper()
		stored, err := p.Doc(d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(d, stored) {
			t.Errorf("returned %+v, Doc gives %+v", d, stored)
		}
		if s := p.State(d); s != state {
			t.Errorf("state is %s, want %s", s, state)
		}
		if notes, err := p.Check(d); err != nil || strings.Join(notes, "\n") != note {
			t.Errorf("check: %q, %v, want %q", notes, err, note)
		}
	}
	d, err := p.Create("report", "w", "x.md", nil, "agent")
	if err != nil {
		t.Fatal(err)
	}
	same(d, "unchecked", "the document is empty")
	same(release(t, p, "y.md", nil), "unchecked", "")
}

// Mistake: the journal in memory shares the list of inputs with the caller, so
// a later change of that list rewrites history.
func TestInputsAreNotSharedWithTheCaller(t *testing.T) {
	p := open(t)
	ref := release(t, p, "input.md", nil).ID + "@2"
	from := []string{ref}
	d, err := p.Create("report", "w", "x.md", from, "agent")
	if err != nil {
		t.Fatal(err)
	}
	from[0] = "REPORT-X@1"
	d.From[0] = "REPORT-Y@1"
	stored, err := p.Doc(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.From[0] != ref {
		t.Errorf("the journal now has input %s, want %s", stored.From[0], ref)
	}
}
