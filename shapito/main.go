// Shapito turns an idea into requirements that can be checked.
// This is the first version of part one: passports, journal, revision store.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const usage = `shapito init
shapito new     -kind KIND -work WORK -path FILE.md [-from ID@REV,...] [-as NAME]
shapito revise  ID -base REV [-change ID] [-as NAME]
shapito check   [ID]
shapito approve ID -rev REV -as NAME
shapito reject  ID -rev REV -reason TEXT -as NAME
shapito status
shapito ready   WORK

kinds: context research goal spec design plan report`

func main() {
	if err := run(os.Args[1:], "."); err != nil {
		fmt.Fprintln(os.Stderr, "shapito:", err)
		os.Exit(1)
	}
}

func run(args []string, dir string) error {
	if len(args) == 0 {
		return errors.New("command expected\n" + usage)
	}
	for _, a := range args {
		if !utf8.ValidString(a) {
			return fmt.Errorf("argument %q is not valid UTF-8", a)
		}
	}
	cmd, args := args[0], args[1:]
	arg := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		arg, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	kind := fs.String("kind", "", "")
	work := fs.String("work", "", "")
	path := fs.String("path", "", "")
	from := fs.String("from", "", "")
	base := fs.Int("base", 0, "")
	rev := fs.Int("rev", 0, "")
	change := fs.String("change", "", "")
	reason := fs.String("reason", "", "")
	as := fs.String("as", "", "")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if cmd == "init" {
		return initProject(dir)
	}
	actor := *as
	if actor == "" {
		actor = "agent"
		if cmd == "approve" || cmd == "reject" {
			return errors.New("say who decides: -as NAME")
		}
	}
	if actor == toolActor {
		return fmt.Errorf("the name %q belongs to the tool", toolActor)
	}
	p, err := openProject(dir)
	if err != nil {
		return err
	}
	defer p.close()
	switch cmd {
	case "new":
		full, err := filepath.Abs(filepath.Join(dir, *path))
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(p.root, full)
		if err != nil {
			return err
		}
		d, err := p.create(*kind, *work, rel, splitRefs(*from), actor)
		if err != nil {
			return err
		}
		fmt.Printf("%s@1 %s\n", d.ID, d.Path)
	case "revise":
		d, err := p.revise(arg, *base, *change, actor)
		if err != nil {
			return err
		}
		fmt.Printf("%s@%d %s\n", d.ID, d.Rev, d.Path)
	case "check":
		return checkAll(p, arg)
	case "approve":
		return p.decide(arg, *rev, true, *reason, actor)
	case "reject":
		if *reason == "" {
			return errors.New("-reason is required")
		}
		return p.decide(arg, *rev, false, *reason, actor)
	case "status":
		list, _ := p.docs()
		for _, d := range list {
			fmt.Printf("%-9s  %s@%d  %s  %s\n", p.state(d), d.ID, d.Rev, d.WorkID, d.Path)
		}
	case "ready":
		if problems := p.ready(arg); len(problems) > 0 {
			return errors.New("not ready:\n  " + strings.Join(problems, "\n  "))
		}
		fmt.Println("ready for part two")
	default:
		return fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
	return nil
}

func checkAll(p *Project, id string) error {
	list, _ := p.docs()
	if id != "" {
		d, err := p.doc(id)
		if err != nil {
			return err
		}
		list = []*Doc{d}
	}
	failed := 0
	for _, d := range list {
		notes, err := p.check(d)
		if err != nil {
			return err
		}
		if len(notes) > 0 {
			failed++
		}
		for _, n := range notes {
			fmt.Printf("%s@%d: %s\n", d.ID, d.Rev, n)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d document(s) with problems", failed)
	}
	fmt.Println("ok")
	return nil
}

func initProject(dir string) error {
	j := filepath.Join(dir, ".sdd", "journal.jsonl")
	if err := os.MkdirAll(filepath.Join(dir, ".sdd", "objects"), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(j, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, os.ErrExist) {
		return errors.New("already initialised")
	}
	if err != nil {
		return err
	}
	fmt.Println("created", j)
	return f.Close()
}
