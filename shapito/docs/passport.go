package docs

import (
	"bytes"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var kinds = map[string]bool{"context": true, "research": true, "goal": true, "spec": true, "design": true, "plan": true, "report": true}

type passport struct {
	Schema  int      `json:"schema_version"`
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	WorkID  string   `json:"work_id"`
	Rev     int      `json:"revision"`
	Created string   `json:"created_at"`
	Updated string   `json:"updated_at"`
	From    []string `json:"derived_from"`
}

// makeID depends only on values that never change after creation.
func makeID(kind, work, created, path string) string {
	h := sha256.Sum256([]byte(strings.Join([]string{kind, work, created, path}, "\x00")))
	tail := strings.ToLower(base32.StdEncoding.EncodeToString(h[:]))[:6]
	return fmt.Sprintf("%s-%s-%s", strings.ToUpper(kind), strings.ReplaceAll(created[:10], "-", ""), tail)
}

func (p passport) render(body []byte) []byte {
	head := fmt.Sprintf("---\nschema_version: %d\nid: %s\nkind: %s\nwork_id: %s\nrevision: %d\ncreated_at: %s\nupdated_at: %s\nderived_from: [%s]\n---\n",
		p.Schema, p.ID, p.Kind, p.WorkID, p.Rev, p.Created, p.Updated, strings.Join(p.From, ", "))
	return append([]byte(head), body...)
}

func parse(raw []byte) (passport, []byte, error) {
	var p passport
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	rest, ok := bytes.CutPrefix(raw, []byte("---\n"))
	if !ok {
		return p, raw, errors.New("no passport at the top of the file")
	}
	head, body, ok := bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return p, raw, errors.New("passport is not closed with ---")
	}
	for _, line := range strings.Split(string(head), "\n") {
		k, v, _ := strings.Cut(line, ":")
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "schema_version":
			p.Schema, _ = strconv.Atoi(v)
		case "id":
			p.ID = v
		case "kind":
			p.Kind = v
		case "work_id":
			p.WorkID = v
		case "revision":
			p.Rev, _ = strconv.Atoi(v)
		case "created_at":
			p.Created = v
		case "updated_at":
			p.Updated = v
		case "derived_from":
			if !strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]") {
				return p, body, errors.New("derived_from must be one line: [ID@1, ID@2]")
			}
			p.From = SplitRefs(v[1 : len(v)-1])
		default:
			return p, body, fmt.Errorf("unknown passport line %q", line)
		}
	}
	return p, body, nil
}

// SplitRefs splits "ID@1, ID@2" and does not check the parts.
func SplitRefs(s string) []string {
	refs := []string{}
	for _, r := range strings.Split(s, ",") {
		if r = strings.TrimSpace(r); r != "" {
			refs = append(refs, r)
		}
	}
	return refs
}

func parseRef(s string) (string, int, error) {
	id, rev, ok := strings.Cut(s, "@")
	n, err := strconv.Atoi(rev)
	if !ok || err != nil || n < 1 {
		return "", 0, fmt.Errorf("%q must look like ID@REVISION", s)
	}
	return id, n, nil
}
