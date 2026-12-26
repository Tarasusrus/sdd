// Package docs keeps documents with passports, their append-only journal and
// the text of every revision. It knows nothing about the rest of Shapito.
package docs

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ToolActor signs what the tool does by itself; no person may use this name.
const ToolActor = "shapito"

// Doc is computed from the journal and never stored.
type Doc struct {
	passport
	Path     string
	content  string
	author   string // who released the current revision
	checked  *event // last check of the current revision
	decision *event // last decision on the current revision
}

func (d *Doc) accepted() bool { return d.decision != nil && *d.decision.OK }

// Docs lists the documents in the order of their creation.
func (p *Project) Docs() []*Doc {
	list, _ := p.docs()
	return list
}

func (p *Project) docs() ([]*Doc, map[string]*Doc) {
	var list []*Doc
	byID := map[string]*Doc{}
	for i := range p.events {
		e := &p.events[i]
		d := byID[e.ID]
		if d == nil && e.Type != "created" {
			continue
		}
		switch e.Type {
		case "created":
			d = &Doc{passport: *e.Pass, Path: e.Path, content: e.Content, author: e.Actor}
			byID[e.ID] = d
			list = append(list, d)
		case "revised":
			d.passport, d.content, d.author = *e.Pass, e.Content, e.Actor
			d.checked, d.decision = nil, nil
		case "checked":
			if e.Rev == d.Rev && e.Content == d.content {
				d.checked = e
			}
		case "decided":
			if e.Rev == d.Rev && e.Content == d.content {
				d.decision = e
			}
		}
	}
	// The caller may change what it gets; the list in the journal must not follow.
	for _, d := range list {
		d.From = slices.Clone(d.From)
	}
	return list, byID
}

// Doc finds a document by its id.
func (p *Project) Doc(id string) (*Doc, error) {
	_, byID := p.docs()
	if d := byID[id]; d != nil {
		return d, nil
	}
	return nil, fmt.Errorf("no document %s in the journal", id)
}

func (p *Project) file(d *Doc) (passport, []byte, error) {
	raw, err := os.ReadFile(filepath.Join(p.root, d.Path))
	if err != nil {
		return passport{}, nil, err
	}
	return parse(raw)
}

// repair puts service fields back as the journal has them. The text and
// derived_from belong to the author and stay as they are in the file.
func (p *Project) repair(d *Doc) (passport, []byte, error) {
	full := filepath.Join(p.root, d.Path)
	raw, err := os.ReadFile(full)
	if err != nil {
		return passport{}, nil, err
	}
	got, body, err := parse(raw)
	if err != nil {
		// A lost passport can be rebuilt; a damaged one may hold the author's edit.
		if bytes.HasPrefix(raw, []byte("---")) {
			return got, body, fmt.Errorf("%s: %w; fix it by hand or remove the whole passport", d.Path, err)
		}
		got = d.passport
	} else if got.ID != d.ID {
		if other, err := p.Doc(got.ID); err == nil {
			return got, body, fmt.Errorf("%s holds the content of %s, expected %s", d.Path, other.ID, d.ID)
		}
	}
	want := d.passport
	want.From = got.From
	if fixed := want.render(body); string(fixed) != string(raw) {
		if err := writeFile(full, fixed); err != nil {
			return got, body, err
		}
		// Printed here and not by the command: the message must appear even if
		// a later step fails, as it did before the package was split off.
		fmt.Printf("%s: passport restored from the journal\n", d.ID)
	}
	return want, body, nil
}

var workRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Create registers a new document and writes its file. The path is relative
// to the project root.
func (p *Project) Create(kind, work, path string, from []string, actor string) (*Doc, error) {
	if !kinds[kind] {
		return nil, fmt.Errorf("unknown kind %q", kind)
	}
	if !workRe.MatchString(work) {
		return nil, errors.New("work must be lowercase latin letters, digits and dashes")
	}
	path = filepath.ToSlash(filepath.Clean(path))
	if !filepath.IsLocal(path) || path == ".sdd" || strings.HasPrefix(path, ".sdd/") || !strings.HasSuffix(path, ".md") {
		return nil, errors.New("path must be a .md file inside the project and outside .sdd")
	}
	if _, err := os.Lstat(filepath.Join(p.root, path)); err == nil {
		return nil, fmt.Errorf("%s already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	list, byID := p.docs()
	for _, d := range list {
		if d.Path == path {
			return nil, fmt.Errorf("%s belongs to %s", path, d.ID)
		}
	}
	if err := p.refsExist(from); err != nil {
		return nil, err
	}
	t := now()
	id := makeID(kind, work, t, path)
	for byID[id] != nil {
		t = now()
		id = makeID(kind, work, t, path)
	}
	pass := passport{Schema: 1, ID: id, Kind: kind, WorkID: work, Rev: 1, Created: t, Updated: t, From: slices.Clone(from)}
	sum, err := p.store(nil)
	if err != nil {
		return nil, err
	}
	// The file goes first: if it cannot be written, the journal stays clean.
	full := filepath.Join(p.root, path)
	if err := writeFile(full, pass.render(nil)); err != nil {
		return nil, err
	}
	if err := p.append(event{Time: t, Type: "created", Actor: actor, WorkID: work, ID: id, Rev: 1, Path: path, Content: sum, Pass: &pass}); err != nil {
		os.Remove(full)
		return nil, err
	}
	return p.Doc(id)
}

func (p *Project) refsExist(refs []string) error {
	for _, r := range refs {
		id, rev, err := parseRef(r)
		if err != nil {
			return err
		}
		d, err := p.Doc(id)
		if err != nil {
			return err
		}
		if rev > d.Rev {
			return fmt.Errorf("%s has no revision %d yet", id, rev)
		}
	}
	return nil
}

// Revise turns the working copy into a new revision. The base revision is
// mandatory: this is what stops one edit from silently overwriting another.
func (p *Project) Revise(id string, base int, change, actor string) (*Doc, error) {
	d, err := p.Doc(id)
	if err != nil {
		return nil, err
	}
	if base != d.Rev {
		return nil, fmt.Errorf("your edit started from revision %d, but %s is at revision %d: read it and redo the edit on top", base, id, d.Rev)
	}
	got, body, err := p.repair(d)
	if err != nil {
		return nil, err
	}
	if digest(body) == d.content && slices.Equal(got.From, d.From) {
		return nil, errors.New("nothing changed since the current revision")
	}
	if err := p.refsExist(got.From); err != nil {
		return nil, err
	}
	var notes []string
	if d.WorkID == "project" && p.everAccepted(id) {
		if err := p.changeAllowed(d, change); err != nil {
			return nil, err
		}
		notes = []string{"change " + change}
	}
	sum, err := p.store(body)
	if err != nil {
		return nil, err
	}
	pass := d.passport
	pass.Rev, pass.Updated, pass.From = d.Rev+1, now(), got.From
	if err := p.append(event{Time: pass.Updated, Type: "revised", Actor: actor, WorkID: d.WorkID, ID: id, Rev: pass.Rev, Content: sum, Pass: &pass, Notes: notes}); err != nil {
		return nil, err
	}
	if d, err = p.Doc(id); err != nil {
		return nil, err
	}
	return d, writeFile(filepath.Join(p.root, d.Path), pass.render(body))
}

func (p *Project) everAccepted(id string) bool {
	return slices.ContainsFunc(p.events, func(e event) bool { return e.ID == id && e.Type == "decided" && *e.OK })
}

func (p *Project) changeAllowed(d *Doc, change string) error {
	if change == "" {
		return fmt.Errorf("%s is shared: write a change document derived from %s@%d, get it approved, then pass -change ID", d.ID, d.ID, d.Rev)
	}
	c, err := p.Doc(change)
	if err != nil {
		return err
	}
	if !c.accepted() || c.decision.Actor == ToolActor {
		return fmt.Errorf("change %s is not approved by anyone", change)
	}
	if !slices.Contains(c.From, fmt.Sprintf("%s@%d", d.ID, d.Rev)) {
		return fmt.Errorf("change %s was not written against %s@%d", change, d.ID, d.Rev)
	}
	return nil
}

// Decide approves (ok) or rejects the current revision of a document.
func (p *Project) Decide(id string, rev int, ok bool, reason, actor string) error {
	d, err := p.Doc(id)
	if err != nil {
		return err
	}
	if rev != d.Rev {
		return fmt.Errorf("%s is at revision %d, not %d", id, d.Rev, rev)
	}
	if actor == d.author {
		return fmt.Errorf("%s released this revision and cannot decide on it", actor)
	}
	if ok {
		if s := p.State(d); s != "waiting" && s != "accepted" {
			return fmt.Errorf("%s@%d is %s: only a checked, unchanged revision can be approved", id, rev, s)
		}
	}
	var notes []string
	if reason != "" {
		notes = []string{reason}
	}
	return p.append(event{Type: "decided", Actor: actor, WorkID: d.WorkID, ID: id, Rev: rev, Content: d.content, OK: &ok, Notes: notes})
}

func (p *Project) stale(d *Doc) []string {
	var out []string
	for _, r := range d.From {
		id, rev, err := parseRef(r)
		if err != nil {
			out = append(out, err.Error())
			continue
		}
		in, err := p.Doc(id)
		switch {
		case err != nil:
			out = append(out, err.Error())
		case in.Rev != rev && !p.appliedChange(id, rev+1, d.ID):
			out = append(out, fmt.Sprintf("input %s is outdated, current revision is %d", r, in.Rev))
		}
	}
	return out
}

// appliedChange: a change stays valid after it has been applied to its target.
func (p *Project) appliedChange(id string, rev int, change string) bool {
	return slices.ContainsFunc(p.events, func(e event) bool {
		return e.Type == "revised" && e.ID == id && e.Rev == rev && slices.Contains(e.Notes, "change "+change)
	})
}

// State is always computed from the journal and the working copy. Only the id
// is taken from d; a document the journal does not know is missing.
func (p *Project) State(d *Doc) string {
	d, err := p.Doc(d.ID)
	if err != nil {
		return "missing"
	}
	got, body, err := p.file(d)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "missing"
	case err != nil:
		return "broken"
	case digest(body) != d.content || !slices.Equal(got.From, d.From):
		return "draft"
	case d.decision != nil && !*d.decision.OK:
		return "rejected"
	case d.checked == nil:
		return "unchecked"
	case !*d.checked.OK:
		return "failed"
	case len(p.stale(d)) > 0:
		return "stale"
	case d.accepted():
		return "accepted"
	}
	return "waiting"
}
