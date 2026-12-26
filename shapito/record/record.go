// Package record is the only way into the event journal and the decisions.
// It writes and never reads back, interprets or decides.
//
// Programs inside containers import it from a separate build, so it depends on
// the standard library alone.
package record

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	version = 1
	mark    = "[secret hidden]"
)

// Say is for programs inside a container: one line about themselves to stdout.
// Who said it and when is not asked: the factory knows that from the container.
func Say(what string, detail any) error {
	b, err := encode(struct {
		V      int    `json:"v"`
		What   string `json:"what"`
		Detail any    `json:"detail"`
	}{version, what, detail})
	if err != nil {
		return err
	}
	// One call, so that lines from parallel goroutines do not mix.
	_, err = os.Stdout.Write(append(b, '\n'))
	return err
}

// Source is whose container a line came from. There is no value for the
// factory: a caller of Output has nothing to forge its events with.
type Source struct{ name string }

var (
	Gateway = Source{"gateway"}
	Bench   = Source{"bench"}
	Program = Source{"program"} // the agent's program
	Agent   = Source{"agent"}   // the agent's own words, not facts
)

// Recorder writes the factory's files and hides the secrets it was given.
type Recorder struct {
	mu   sync.Mutex
	hide *strings.Replacer
}

var hideable = regexp.MustCompile(`^[A-Za-z0-9_.~+/=-]{16,}$`) // shorter ones occur in ordinary text, other signs have many spellings
var quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)           // strings of a JSON text; its numbers stay as they are

// New takes every secret known to the factory; one it cannot hide reliably is an
// error. A secret split between two lines, or encoded, will not be recognised.
func New(secrets ...string) (*Recorder, error) {
	var forms, pairs []string
	for i, s := range secrets {
		// Commands that print a login end it with a newline; the leak will not have it.
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !hideable.MatchString(s) || strings.ToLower(s) == strings.ToUpper(s) { // no letter: a number has endless spellings in JSON
			return nil, fmt.Errorf("secret %d cannot be hidden: want at least 16 Latin letters, digits or - _ . ~ + / =, with at least one letter", i+1)
		}
		forms = append(forms, s, strings.ReplaceAll(s, "/", `\/`)) // many programs write / so in JSON
	}
	// Longest first: otherwise a secret that begins with another leaves its tail.
	slices.SortFunc(forms, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	for _, f := range forms {
		pairs = append(pairs, f, mark)
	}
	return &Recorder{hide: strings.NewReplacer(pairs...)}, nil
}

// hideJSON looks at values of strings: in their spelling the "n" of "\n" could pass for a part of a secret.
// A text that is not JSON has no values and is searched as it is.
func (r *Recorder) hideJSON(text string) string {
	plain := r.hide.Replace(text)
	if plain == text && !strings.Contains(text, `\`) || !json.Valid([]byte(text)) {
		return plain // the first check also spares long lines: quoted is slow on them
	}
	return quoted.ReplaceAllStringFunc(text, func(old string) string {
		var value string
		_ = json.Unmarshal([]byte(old), &value) // a string of valid JSON always decodes
		if hidden := r.hide.Replace(value); hidden != value {
			b, _ := encode(hidden) // a string always encodes
			return string(b)
		}
		return old
	})
}

// Info is run.json: what the run was made of.
type Info struct {
	Role            string            `json:"role"`
	RoleDigest      string            `json:"role_digest"`
	Agent           string            `json:"agent"`
	Model           string            `json:"model"`
	Images          map[string]string `json:"images"`
	Containers      map[string]string `json:"containers"`
	StartCommit     string            `json:"start_commit"`
	CandidateCommit string            `json:"candidate_commit"`
}

// Start is everything recorded before the containers exist. The texts are
// stored as given: their formats belong to other packages.
type Start struct {
	Assignment []byte
	Grant      []byte
	Brief      []byte
	Info       Info
}

// Run is the record of one run. The name of its folder is the run number.
type Run struct {
	rec *Recorder
	dir string
}

// Create makes the folder of a run. An existing folder is an error: it holds
// the history of another run.
func (r *Recorder) Create(dir string, s Start) (*Run, error) {
	// Closed to other users: a secret unknown to the factory may still get in.
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	run := &Run{rec: r, dir: dir}
	info, err := encode(struct {
		V   int    `json:"v"`
		Run string `json:"run"`
		Info
	}{version, run.id(), s.Info})
	if err != nil {
		return nil, err
	}
	for _, f := range []struct {
		name string
		text string
	}{{"assignment.json", r.hideJSON(string(s.Assignment))}, {"grant.json", r.hideJSON(string(s.Grant))}, {"brief.md", r.hide.Replace(string(s.Brief))}, {"run.json", r.hideJSON(string(info))}} {
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.text), 0o600); err != nil {
			return nil, err
		}
	}
	return run, nil
}

func (r *Run) id() string { return filepath.Base(r.dir) }

// Begin opens the cycle. If it fails, no container may be created: nobody
// would notice that the run never ended.
func (r *Run) Begin(deadline time.Time) error {
	return r.factory("begin", map[string]any{"deadline": deadline.Format(time.RFC3339Nano)})
}

// End closes the cycle. exitCode is nil when there is none to report.
func (r *Run) End(outcome string, exitCode *int) error {
	return r.factory("end", map[string]any{"outcome": outcome, "exit_code": exitCode})
}

// Delivery comes after End, when the result is assembled.
func (r *Run) Delivery(changed, dropped []string) error {
	return r.factory("delivery", map[string]any{"changed": changed, "dropped": dropped})
}

// Output records one line of a container as it is. Whatever the line says
// about its origin stays inside "line". Bytes that are not UTF-8 are replaced,
// because JSON cannot hold them.
func (r *Run) Output(from Source, line string) error {
	b, _ := encode(r.rec.hideJSON(line)) // a string always encodes
	return r.event("output", from.name, map[string]any{}, false, `,"line":`+string(b))
}

func (r *Run) factory(name string, fields map[string]any) error {
	return r.event(name, "factory", fields, true, "")
}

func (r *Run) event(name, from string, fields map[string]any, durable bool, hidden string) error {
	fields["v"], fields["cycle"], fields["event"], fields["from"] = version, r.id(), name, from
	return r.rec.add(filepath.Join(r.dir, "events.jsonl"), durable, hidden, func(now string) any {
		fields["at"] = now
		return fields
	})
}

// Outcome is what a decision says about the assignment.
type Outcome string

const (
	Accepted        Outcome = "accepted"
	Rejected        Outcome = "rejected"
	StructureFailed Outcome = "structure_failed"
	InvalidVerdict  Outcome = "invalid_verdict"
	RunFailed       Outcome = "run_failed"
	Closed          Outcome = "closed"
)

// Decision is one line of decisions.jsonl. Verdict is a full copy, so that the
// decision outlives the run and the candidate. It must be valid JSON or empty.
type Decision struct {
	AssignmentID     string            `json:"assignment_id"`
	AssignmentDigest string            `json:"assignment_digest"`
	Goal             string            `json:"goal"`
	GoalDigest       string            `json:"goal_digest"`
	InputsDigests    map[string]string `json:"inputs_digests"`
	StartCommit      string            `json:"start_commit"`
	CandidateCommit  string            `json:"candidate_commit"`
	AuthorRun        string            `json:"author_run"`
	ReviewRun        string            `json:"review_run"`
	Outcome          Outcome           `json:"outcome"`
	Reason           string            `json:"reason"`
	Verdict          json.RawMessage   `json:"verdict"`
}

// Decide adds a decision to the file of the work.
func (r *Recorder) Decide(path string, d Decision) error {
	if len(d.Verdict) == 0 {
		d.Verdict = nil // empty but not nil is an error to the encoder
	}
	return r.add(path, true, "", func(now string) any {
		return struct {
			V    int    `json:"v"`
			Time string `json:"time"`
			Decision
		}{version, now, d}
	})
}

// add appends one line. The newline goes before the line, not after it: a line
// cut off by a crash or a full disk is then closed by the next one, and there
// is no need to read the file to find out. The price: the last line has no
// newline at its end, so a reader tells a cut-off line by its broken JSON.
// hidden is a ready field for the end of the line: hiding it again, now as a
// value inside the line, would take "n" of its "\n" for a part of a secret.
func (r *Recorder) add(path string, durable bool, hidden string, line func(now string) any) error {
	// The time is taken under the lock, so the order of lines is the order of time.
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := encode(line(time.Now().Format(time.RFC3339Nano)))
	if err != nil {
		return err
	}
	text := strings.TrimSuffix(r.hideJSON(string(b)), "}") + hidden + "}"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 0 {
		text = "\n" + text
	}
	if _, err := f.WriteString(text); err != nil {
		return err
	}
	// Output is not synced: there is a lot of it, and it only has to survive
	// the death of the factory, not of the computer.
	if !durable {
		return nil
	}
	return f.Sync()
}

// encode leaves <, > and & as they are: lines are recorded as is.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), err
}
