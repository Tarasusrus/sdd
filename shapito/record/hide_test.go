package record

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// The line is hidden apart from its event: the event must not lose its own hiding.
func TestEventAroundOutputIsHidden(t *testing.T) {
	const secret = "nabcdefghijklmnop"
	run, err := recorder(t, secret).Create(filepath.Join(t.TempDir(), secret), Start{})
	must(t, err)
	line := `{"x":"\nabcdefghijklmnop"}` // a newline and 16 letters, not the secret
	must(t, run.Output(Program, line))
	if e := events(t, run)[0]; e["cycle"] != mark || e["line"] != line {
		t.Errorf("recorded %v", e)
	}
}

// hideJSON finds strings itself: it must not lose their borders or touch what
// has no secret.
func TestHideJSONChangesOnlySecrets(t *testing.T) {
	const secret = "a234567890123456"
	rec := recorder(t, secret, "abcdefgh+ijklmnop")
	for name, c := range map[string]struct{ text, want string }{
		"nothing to hide":     {`{"b":"\u003c\/\ud800","a":[-1.50e+3,true,null,""]}`, `{"b":"\u003c\/\ud800","a":[-1.50e+3,true,null,""]}`},
		"quote and backslash": {`["\"","\\","` + secret + `\\",2]`, `["\"","\\","` + mark + `\\",2]`},
		"key":                 {`{"` + secret + `":1}`, `{"` + mark + `":1}`},
		"code of a character": {`["abcdefgh\u002bijklmnop"]`, `["` + mark + `"]`},
	} {
		got := rec.hideJSON(c.text)
		if got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
		if !json.Valid([]byte(got)) {
			t.Errorf("%s: not JSON: %s", name, got)
		}
	}
}
