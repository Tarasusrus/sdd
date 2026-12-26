package record

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewRefusesSecretsItCannotHide(t *testing.T) {
	const good = "good-secret-0123456789"
	// Every bad secret contains core, so that a leak into the error is seen
	// however the error quotes the secret.
	const core = "Zq7Zq7"
	for name, secret := range map[string]string{
		"15 signs":              core + "abcdefghi",
		"15 signs and spaces":   "  " + core + "abcdefghi\n",
		"quote":                 core + `"abcdefghijklmnop`,
		"backslash":             core + `\abcdefghijklmnop`,
		"ampersand":             core + "&abcdefghijklmnop",
		"colon":                 core + ":abcdefghijklmnop",
		"comma":                 core + ",abcdefghijklmnop",
		"at sign":               core + "@abcdefghijklmnop",
		"space inside":          core + " abcdefghijklmnop",
		"newline inside":        core + "\nabcdefghijklmnop",
		"Cyrillic letter":       core + "abcdefghijklmnopж",
		"digit of other script": core + "abcdefghijklmnop٣",
		"not UTF-8":             core + "abcdefghijklmnop\xff",
		"zero byte":             core + "abcdefghijklmnop\x00",
	} {
		// The bad one is last: every secret is checked, not only the first.
		_, err := New("", good, secret)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), core) {
			t.Errorf("%s: the error names the secret: %v", name, err)
		}
	}
}

// A number has endless spellings in JSON, so a secret must have a Latin letter.
func TestNewRefusesSecretsWithoutLetters(t *testing.T) {
	for name, c := range map[string]struct{ secret, core string }{
		"digits":           {"1234567890123456", "123456"},
		"digits and marks": {"1234.5678-9012345", "1234.5"},
		"only marks":       {"-_.~+/=-_.~+/=-_", "/=-_."},
	} {
		_, err := New("", "good-secret-0123456789", c.secret)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), c.core) {
			t.Errorf("%s: the error names the secret: %v", name, err)
		}
	}
}

func TestNewAcceptsSecretsItCanHide(t *testing.T) {
	for name, secret := range map[string]string{
		"16 signs":             "abcdefghijklmnop",
		"16 signs in spaces":   " \tabcdefghijklmnop\r\n",
		"all allowed marks":    "-_.~+/=-_.~+/=-a",
		"one letter, first":    "Z234567890123456",
		"one letter, last":     "123456789012345z",
		"like a number":        "1234567890e12345",
		"ends of the alphabet": "azAZ09azAZ09azAZ",
		"long":                 strings.Repeat("aB3-", 1024),
	} {
		rec, err := New(secret)
		if err != nil {
			t.Errorf("%s: refused", name)
			continue
		}
		run, err := rec.Create(filepath.Join(t.TempDir(), "run-7"), Start{})
		must(t, err)
		must(t, run.Output(Program, "<"+strings.TrimSpace(secret)+">"))
		if got := events(t, run)[0]["line"]; got != "<"+mark+">" {
			t.Errorf("%s: not hidden", name)
		}
	}
}

func TestEmptySecretsAreSkipped(t *testing.T) {
	_, run := newRun(t, "", "   ", " \t\r\n", "abcdefghijklmnop")
	must(t, run.Output(Program, "a b abcdefghijklmnop"))
	if got := events(t, run)[0]["line"]; got != "a b "+mark {
		t.Errorf("recorded %q", got)
	}
}

// Many programs write "/" inside JSON as "\/". Files before the start and
// verdicts come from outside, so an accepted secret may arrive spelled this way.
func TestSecretWithEscapedSlashIsHidden(t *testing.T) {
	const secret = "abcdefgh/ijklmnop/q"
	inJSON := []byte(`{"x":"abcdefgh\/ijklmnop\/q"}`)
	rec := recorder(t, secret)
	dir := t.TempDir()
	run, err := rec.Create(filepath.Join(dir, "run-7"), Start{Assignment: inJSON, Grant: inJSON, Brief: inJSON})
	must(t, err)
	must(t, run.Output(Program, string(inJSON)))
	decisions := filepath.Join(dir, "decisions.jsonl")
	must(t, rec.Decide(decisions, Decision{Reason: string(inJSON), Verdict: inJSON}))
	d := parseLine(t, read(t, decisions))
	verdict, err := json.Marshal(d["verdict"])
	must(t, err)
	for name, got := range map[string]string{
		"assignment.json": read(t, filepath.Join(run.dir, "assignment.json")),
		"grant.json":      read(t, filepath.Join(run.dir, "grant.json")),
		"brief.md":        read(t, filepath.Join(run.dir, "brief.md")),
		"output":          events(t, run)[0]["line"].(string),
		"reason":          d["reason"].(string),
		"verdict":         string(verdict),
	} {
		if strings.Contains(strings.ReplaceAll(got, `\/`, "/"), secret) {
			t.Errorf("%s: the secret is there: %s", name, got)
		}
	}
}

// A secret may look like a piece of JSON itself: the letter of an escape.
// Hiding it must not break the line around it.
func TestHidingKeepsLinesJSON(t *testing.T) {
	for name, c := range map[string]struct{ secret, text, verdict string }{
		"letter of a newline": {"nabcdefghijklmnop", "\nabcdefghijklmnop", `{"x":"\nabcdefghijklmnop"}`},
		"code of a character": {"u001babcdefghijk", "\x1babcdefghijk", `{"x":"\u001babcdefghijk"}`},
	} {
		t.Run(name, func(t *testing.T) {
			rec := recorder(t, c.secret)
			dir := t.TempDir()
			run, err := rec.Create(filepath.Join(dir, "run-7"), Start{Info: Info{Model: c.text}})
			must(t, err)
			must(t, run.Output(Program, c.text))
			must(t, run.End(c.text, nil))
			decisions := filepath.Join(dir, "decisions.jsonl")
			must(t, rec.Decide(decisions, Decision{Reason: c.text}))
			must(t, rec.Decide(decisions, Decision{Verdict: json.RawMessage(c.verdict)}))
			for _, file := range []string{filepath.Join(run.dir, "run.json"), filepath.Join(run.dir, "events.jsonl"), decisions} {
				for _, line := range strings.Split(read(t, file), "\n") {
					if !json.Valid([]byte(line)) {
						t.Errorf("%s: not JSON: %s", filepath.Base(file), line)
					}
				}
			}
		})
	}
}

func TestDecisionWithoutVerdictIsRecorded(t *testing.T) {
	for name, verdict := range map[string]json.RawMessage{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "decisions.jsonl")
			must(t, recorder(t).Decide(path, Decision{Outcome: RunFailed, Reason: "no answer", Verdict: verdict}))
			d := parseLine(t, read(t, path))
			if v, ok := d["verdict"]; !ok || v != nil {
				t.Errorf("verdict: %v, present: %v; want null", v, ok)
			}
			if d["outcome"] != "run_failed" || d["reason"] != "no answer" {
				t.Errorf("the rest of the decision is lost: %v", d)
			}
		})
	}
}
