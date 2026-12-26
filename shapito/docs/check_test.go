package docs

import (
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
