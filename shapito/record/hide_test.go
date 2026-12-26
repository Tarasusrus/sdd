package record

import (
	"encoding/json"
	"testing"
)

// hideJSON finds strings and numbers itself: it must not lose their borders or
// touch what has no secret.
func TestHideJSONChangesOnlySecrets(t *testing.T) {
	const secret = "1234567890123456"
	rec := recorder(t, secret, "abcdefgh+ijklmnop")
	for name, c := range map[string]struct{ text, want string }{
		"nothing to hide":     {`{"b":"\u003c\/\ud800","a":[-1.50e+3,true,null,""]}`, `{"b":"\u003c\/\ud800","a":[-1.50e+3,true,null,""]}`},
		"quote and backslash": {`["\"","\\","` + secret + `\\",2]`, `["\"","\\","` + mark + `\\",2]`},
		"key":                 {`{"` + secret + `":1}`, `{"` + mark + `":1}`},
		"part of a number":    {`[-0.` + secret + `e+5,7]`, `["-0.` + mark + `e+5",7]`},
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
