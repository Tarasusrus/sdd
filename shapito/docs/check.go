package docs

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

var (
	reqRe   = regexp.MustCompile(`^### (REQ-(\d+))\b`)
	looseRe = regexp.MustCompile(`^\s*(#+\s*\**REQ\b|([-*+]|\d+\.)\s+\**AC\b|\**AC-\d)`)
	acRe    = regexp.MustCompile(`^- (AC-(\d+)\.\d+)\b(.*)`)
)

var sections = map[string][]string{
	"context": {"## Decided", "## Rejected", "## Direction", "## Open", "## Sources"},
	"goal":    {"## Problem", "## Outcome", "## Out of scope", "## Assumptions"},
	"spec":    {"## Limits"},
}

// Check verifies the recorded revision, repairs service fields of the passport
// and accepts working documents that need no separate approval. Only the id is
// taken from d, the rest comes from the journal.
func (p *Project) Check(d *Doc) ([]string, error) {
	d, err := p.Doc(d.ID)
	if err != nil {
		return nil, err
	}
	got, body, err := p.repair(d)
	if os.IsNotExist(err) {
		return []string{"the file is missing: " + d.Path}, nil
	}
	if err != nil {
		return []string{err.Error()}, nil
	}
	if digest(body) != d.content || !slices.Equal(got.From, d.From) {
		return []string{fmt.Sprintf("the file has unrecorded edits: run `shapito revise %s -base %d`", d.ID, d.Rev)}, nil
	}
	text, err := p.text(d.content)
	if err != nil {
		return []string{err.Error()}, nil
	}
	notes := append(p.stale(d), checkText(d.Kind, string(text))...)
	if makeID(d.Kind, d.WorkID, d.Created, d.Path) != d.ID {
		notes = append(notes, "the id does not match the creation record")
	}
	if d.Kind == "spec" && d.WorkID != "project" && !p.fromAcceptedGoal(d) {
		notes = append(notes, "derived_from must include an approved goal of this work")
	}
	ok := len(notes) == 0
	if d.checked == nil || !slices.Equal(d.checked.Notes, notes) {
		if err := p.append(event{Type: "checked", Actor: ToolActor, WorkID: d.WorkID, ID: d.ID, Rev: d.Rev, Content: d.content, OK: &ok, Notes: notes}); err != nil {
			return nil, err
		}
	}
	if ok && d.decision == nil && !p.needsApproval(d) {
		return nil, p.append(event{Type: "decided", Actor: ToolActor, WorkID: d.WorkID, ID: d.ID, Rev: d.Rev, Content: d.content, OK: &ok})
	}
	return notes, nil
}

// needsApproval: the goal belongs to the owner; shared documents and changes
// to them need somebody other than the author.
func (p *Project) needsApproval(d *Doc) bool {
	if d.Kind == "goal" || d.WorkID == "project" {
		return true
	}
	for _, r := range d.From {
		id, _, _ := parseRef(r)
		if in, err := p.Doc(id); err == nil && in.WorkID == "project" && in.Kind == d.Kind {
			return true
		}
	}
	return false
}

func (p *Project) fromAcceptedGoal(d *Doc) bool {
	for _, r := range d.From {
		id, rev, _ := parseRef(r)
		if g, err := p.Doc(id); err == nil && g.Kind == "goal" && g.WorkID == d.WorkID && g.Rev == rev && g.accepted() {
			return true
		}
	}
	return false
}

func checkText(kind, text string) []string {
	if strings.TrimSpace(text) == "" {
		return []string{"the document is empty"}
	}
	var notes []string
	for _, s := range sections[kind] {
		_, after, ok := strings.Cut("\n"+text+"\n", "\n"+s+"\n")
		if !ok {
			notes = append(notes, "missing section: "+s)
			continue
		}
		inside, _, _ := strings.Cut("\n"+after, "\n## ")
		if strings.TrimSpace(inside) == "" {
			notes = append(notes, "empty section: "+s)
		}
	}
	if kind == "spec" {
		notes = append(notes, checkRequirements(text)...)
	}
	return notes
}

func checkRequirements(text string) []string {
	var notes []string
	seen := map[string]bool{}
	req, num := "", ""
	hasProblem, criteria := false, 0
	finish := func() {
		if req == "" {
			return
		}
		if !hasProblem {
			notes = append(notes, req+" does not say which problem it solves (`Problem: ...`)")
		}
		if criteria == 0 {
			notes = append(notes, req+" has no acceptance criterion")
		}
	}
	unique := func(id string) {
		if seen[id] {
			notes = append(notes, id+" is used twice")
		}
		seen[id] = true
	}
	for _, line := range strings.Split(text, "\n") {
		if m := reqRe.FindStringSubmatch(line); m != nil {
			finish()
			req, num, hasProblem, criteria = m[1], m[2], false, 0
			unique(req)
		} else if m := acRe.FindStringSubmatch(line); m != nil {
			unique(m[1])
			if m[2] != num {
				notes = append(notes, m[1]+" is not under its requirement")
			}
			if _, how, ok := strings.Cut(m[3], "Check:"); !ok || strings.TrimSpace(how) == "" {
				notes = append(notes, m[1]+" does not say how to check it (`Check: ...`)")
			}
			criteria++
		} else if v, ok := strings.CutPrefix(line, "Problem:"); ok && strings.TrimSpace(v) != "" {
			hasProblem = true
		} else if looseRe.MatchString(line) {
			notes = append(notes, fmt.Sprintf("not in the required format: %q", line))
		}
	}
	finish()
	if req == "" {
		notes = append(notes, "no requirements found (`### REQ-1 Title`)")
	}
	return notes
}

// Ready tells whether the work can be handed to part two.
func (p *Project) Ready(work string) []string {
	var problems []string
	list, _ := p.docs()
	found := map[string]bool{}
	for _, d := range list {
		if d.WorkID != work {
			continue
		}
		if s := p.State(d); s != "accepted" {
			problems = append(problems, fmt.Sprintf("%s (%s) is %s", d.ID, d.Path, s))
			continue
		}
		for _, r := range d.From {
			id, _, _ := parseRef(r)
			if in, err := p.Doc(id); err != nil || !in.accepted() {
				problems = append(problems, fmt.Sprintf("%s relies on %s, which is not accepted", d.ID, r))
			}
		}
		found[d.Kind] = true
	}
	for _, k := range []string{"context", "goal", "spec"} {
		if !found[k] {
			problems = append(problems, "no accepted "+k)
		}
	}
	return problems
}
