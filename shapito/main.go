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

	"github.com/Tarasusrus/shapito/shapito/docs"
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
		return docs.Init(dir)
	}
	actor := *as
	if actor == "" {
		actor = "agent"
		if cmd == "approve" || cmd == "reject" {
			return errors.New("say who decides: -as NAME")
		}
	}
	if actor == docs.ToolActor {
		return fmt.Errorf("the name %q belongs to the tool", docs.ToolActor)
	}
	p, err := docs.Open(dir)
	if err != nil {
		return err
	}
	defer p.Close()
	switch cmd {
	case "new":
		full, err := filepath.Abs(filepath.Join(dir, *path))
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(p.Root(), full)
		if err != nil {
			return err
		}
		d, err := p.Create(*kind, *work, rel, docs.SplitRefs(*from), actor)
		if err != nil {
			return err
		}
		fmt.Printf("%s@1 %s\n", d.ID, d.Path)
	case "revise":
		d, err := p.Revise(arg, *base, *change, actor)
		if err != nil {
			return err
		}
		fmt.Printf("%s@%d %s\n", d.ID, d.Rev, d.Path)
	case "check":
		return checkAll(p, arg)
	case "approve":
		return p.Decide(arg, *rev, true, *reason, actor)
	case "reject":
		if *reason == "" {
			return errors.New("-reason is required")
		}
		return p.Decide(arg, *rev, false, *reason, actor)
	case "status":
		for _, d := range p.Docs() {
			fmt.Printf("%-9s  %s@%d  %s  %s\n", p.State(d), d.ID, d.Rev, d.WorkID, d.Path)
		}
	case "ready":
		if problems := p.Ready(arg); len(problems) > 0 {
			return errors.New("not ready:\n  " + strings.Join(problems, "\n  "))
		}
		fmt.Println("ready for part two")
	default:
		return fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
	return nil
}

func checkAll(p *docs.Project, id string) error {
	list := p.Docs()
	if id != "" {
		d, err := p.Doc(id)
		if err != nil {
			return err
		}
		list = []*docs.Doc{d}
	}
	failed := 0
	for _, d := range list {
		notes, err := p.Check(d)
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
