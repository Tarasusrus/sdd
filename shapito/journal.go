package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Event is one journal line. Sum covers every other field.
type Event struct {
	Time    string    `json:"time"`
	Type    string    `json:"type"`
	Actor   string    `json:"actor"`
	WorkID  string    `json:"work_id"`
	ID      string    `json:"id,omitempty"`
	Rev     int       `json:"revision,omitempty"`
	Path    string    `json:"path,omitempty"`
	Content string    `json:"content,omitempty"`
	Pass    *Passport `json:"passport,omitempty"`
	OK      *bool     `json:"ok,omitempty"`
	Notes   []string  `json:"notes,omitempty"`
	Sum     string    `json:"sum"`
}

func digest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (e Event) digest() string {
	e.Sum = ""
	b, _ := json.Marshal(e)
	return digest(b)
}

// Project is an opened folder. All methods run under the project lock.
type Project struct {
	root   string
	lock   *os.File
	events []Event
}

func (p *Project) journal() string { return filepath.Join(p.root, ".sdd", "journal.jsonl") }

func openProject(start string) (*Project, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return nil, err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".sdd", "journal.jsonl")); err == nil {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			return nil, errors.New("no Shapito project here: run `shapito init` first")
		}
		dir = up
	}
	p := &Project{root: dir}
	p.lock, err = os.OpenFile(filepath.Join(dir, ".sdd", "lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(p.lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	if err := p.load(); err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

func (p *Project) close() { p.lock.Close() }

// load reads the journal. A last line cut off mid-write is dropped; damage
// anywhere else is an error, because history must not change.
func (p *Project) load() error {
	raw, err := os.ReadFile(p.journal())
	if err != nil {
		return err
	}
	good := 0
	for n := 1; good < len(raw); n++ {
		line, _, complete := bytes.Cut(raw[good:], []byte("\n"))
		var e Event
		bad := json.Unmarshal(line, &e) != nil || e.Sum != e.digest()
		if !complete {
			if bad {
				return os.Truncate(p.journal(), int64(good))
			}
			f, err := os.OpenFile(p.journal(), os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			defer f.Close()
			p.events = append(p.events, e)
			_, err = f.WriteString("\n")
			return err
		}
		if bad {
			return fmt.Errorf("journal line %d is damaged or was edited by hand", n)
		}
		p.events = append(p.events, e)
		good += len(line) + 1
	}
	return nil
}

func (p *Project) append(e Event) error {
	if e.Time == "" {
		e.Time = now()
	}
	e.Sum = e.digest()
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(p.journal(), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	p.events = append(p.events, e)
	return nil
}

func (p *Project) object(sum string) string { return filepath.Join(p.root, ".sdd", "objects", sum) }

// store keeps the text of a revision under its own checksum.
func (p *Project) store(text []byte) (string, error) {
	sum := digest(text)
	if _, err := p.text(sum); err == nil {
		return sum, nil
	}
	return sum, writeFile(p.object(sum), text)
}

func (p *Project) text(sum string) ([]byte, error) {
	b, err := os.ReadFile(p.object(sum))
	if err != nil {
		return nil, err
	}
	if digest(b) != sum {
		return nil, fmt.Errorf("stored text %s does not match its checksum", sum[:12])
	}
	return b, nil
}

// writeFile replaces a file in one step, so a crash leaves old or new, never half.
func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".shapito-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func now() string { return time.Now().Format(time.RFC3339Nano) }
