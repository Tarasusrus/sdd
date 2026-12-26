package record

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	spelled = "abcdefgh/ijklmnop=q"
	newline = "nabcdefghijklmnop" // with a backslash before it, the first letter is a newline
)

// Around the secrets stands what a rewrite of the whole text would change:
// spaces, order, equal keys, spelling of characters and numbers.
const (
	spelledText = `{ "z": "abcdefgh/ijklmnop=q",  "plain":"\u003c\/\ud800 <&>",
	"slash": "abcdefgh\/ijklmnop=q", "big": 10000000000000000000001, "n":1.50e+3,
	"code": ["\u0061bcdefgh/ijklmnop\u003dq", "Bearer \u0061bcdefgh\/ijklmnop\u003Dq."],
	"abcdefgh\u002fijklmnop=q": null, "same":1, "same":2,
	"number": 9081726354433221, "a":[ ] }
`
	spelledWant = `{ "z": "[secret hidden]",  "plain":"\u003c\/\ud800 <&>",
	"slash": "[secret hidden]", "big": 10000000000000000000001, "n":1.50e+3,
	"code": ["[secret hidden]", "Bearer [secret hidden]."],
	"[secret hidden]": null, "same":1, "same":2,
	"number": 9081726354433221, "a":[ ] }
`
	// No value here has a secret: the first has a newline and 16 letters, the
	// second a backslash and the characters u0061.
	lookalike = `{"x":"\nabcdefghijklmnop", "y":"\\u0061bcdefgh/ijklmnop=q"}`
)

// created returns what Create wrote for a text given as both JSON files.
func created(t *testing.T, text string) map[string]string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "run-7")
	_, err := recorder(t, spelled, newline).Create(dir, Start{Assignment: []byte(text), Grant: []byte(text)})
	must(t, err)
	return map[string]string{
		"assignment.json": read(t, filepath.Join(dir, "assignment.json")),
		"grant.json":      read(t, filepath.Join(dir, "grant.json")),
	}
}

// recorded returns the line that a reader of the journal gets.
func recorded(t *testing.T, line string) string {
	t.Helper()
	_, run := newRun(t, spelled, newline)
	must(t, run.Output(Program, line))
	return events(t, run)[0]["line"].(string)
}

func same(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\ngot  %s\nwant %s", name, got, want)
	}
	if json.Valid([]byte(want)) && !json.Valid([]byte(got)) {
		t.Errorf("%s: not JSON any more", name)
	}
}

func TestFilesHideSecretInAnySpelling(t *testing.T) {
	for name, got := range created(t, spelledText) {
		same(t, name, got, spelledWant)
	}
}

func TestFilesKeepWhatOnlyLooksLikeSecret(t *testing.T) {
	for name, got := range created(t, lookalike) {
		same(t, name, got, lookalike)
	}
}

// A secret may read as a number, with "e" for its only letter. Then the string
// is hidden, and the number stays a number.
func TestNumbersInJSONStay(t *testing.T) {
	const (
		secret = "12345e678901234567"
		text   = `{"n":12345e678901234567, "s":"12345e678901234567", "m":[-0.12345e678901234567]}`
		want   = `{"n":12345e678901234567, "s":"[secret hidden]", "m":[-0.12345e678901234567]}`
	)
	run, err := recorder(t, secret).Create(filepath.Join(t.TempDir(), "run-7"), Start{Assignment: []byte(text), Grant: []byte(text)})
	must(t, err)
	must(t, run.Output(Program, text))
	same(t, "assignment.json", read(t, filepath.Join(run.dir, "assignment.json")), want)
	same(t, "grant.json", read(t, filepath.Join(run.dir, "grant.json")), want)
	same(t, "output", events(t, run)[0]["line"].(string), want)
}

// Create does not check the texts, so a cut-off one gets here too.
func TestFilesThatAreNotJSONAreHiddenAsText(t *testing.T) {
	for name, got := range created(t, `{"id":"T-1","n":9081726354433221,"x":"abcdefgh/ijklmnop=q`) {
		same(t, name, got, `{"id":"T-1","n":9081726354433221,"x":"[secret hidden]`)
	}
}

func TestOutputHidesSecretInAnySpelling(t *testing.T) {
	for name, c := range map[string]struct{ line, want string }{
		"object":       {spelledText, spelledWant},
		"whole string": {`"\u0061bcdefgh/ijklmnop=q"`, `"[secret hidden]"`},
	} {
		same(t, name, recorded(t, c.line), c.want)
	}
}

func TestOutputKeepsWhatOnlyLooksLikeSecret(t *testing.T) {
	same(t, "line", recorded(t, lookalike), lookalike)
}

func TestOutputThatIsNotJSONIsHiddenAsText(t *testing.T) {
	for name, c := range map[string]struct{ line, want string }{
		"JSON after text": {`n=abcdefgh/ijklmnop=q {"x":"abcdefgh\/ijklmnop=q"}`, `n=[secret hidden] {"x":"[secret hidden]"}`},
		"two values":      {`{"x":"abcdefgh/ijklmnop=q"} {"n":1.50}`, `{"x":"[secret hidden]"} {"n":1.50}`},
		"cut off":         {`{"a":"b","x":"abcdefgh/ijklmnop=q`, `{"a":"b","x":"[secret hidden]`},
	} {
		same(t, name, recorded(t, c.line), c.want)
	}
}

// The measure is the encoder, which passes over the same line: a limit in
// seconds would depend on the computer. Going through the line without need
// costs 60 encodings and more, checking that it is JSON costs up to 20.
func TestLongOutputIsFast(t *testing.T) {
	for name, line := range map[string]string{
		"text": strings.Repeat("x", 1<<20),
		"JSON": "[" + strings.Repeat("1,", 1<<19) + "1]",
	} {
		_, run := newRun(t, spelled, newline)
		fastest := func(f func() error) time.Duration {
			best := time.Hour
			for range 5 {
				start := time.Now()
				must(t, f())
				best = min(best, time.Since(start))
			}
			return best
		}
		encoding := fastest(func() error { _, err := json.Marshal(line); return err })
		output := fastest(func() error { return run.Output(Program, line) })
		t.Logf("%s: encoding %v, output %v", name, encoding, output)
		if output > 45*encoding {
			t.Errorf("%s: output takes %v, encoding alone %v", name, output, encoding)
		}
	}
}
