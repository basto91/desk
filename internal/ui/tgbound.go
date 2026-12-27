package ui

import (
	"errors"
	"fmt"
	"text/template"
	"text/template/parse"
)

// A theme runs on the UI goroutine and a template can't be stopped, so
// tgBound weighs it before it ever runs: no template that calls itself,
// render only by a quoted name, range only over a message's own lists,
// and the steps all that adds up to under tgSteps. What's left is bounded
// by the message's size; tgTheme caps every text a function makes, so no
// string doubles its way out of memory either.

// tgSteps is the most work a theme may plan for one message, a range
// counted as tgRangeRuns runs of its body.
const tgSteps = 100_000

// tgRangeRuns is how many items tgBound counts a list as: more than a
// card's links or a question's options usually are (more only costs
// time, in proportion).
const tgRangeRuns = 20

// tgBound is an error when one of t's kinds could run away.
func tgBound(t *template.Template) error {
	w := tgWeigh{t: t, cost: map[string]int{}, busy: map[string]bool{}}
	for _, k := range tgKinds {
		c, err := w.of(k)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		if c > tgSteps {
			return fmt.Errorf("%s: too much work for one message", k)
		}
	}
	return nil
}

// tgWeigh counts a theme's steps, each template once.
type tgWeigh struct {
	t    *template.Template
	cost map[string]int
	busy map[string]bool // being weighed: a call back to one is a loop
}

// tgAdd is a + b, held just past tgSteps so a sum can't overflow.
func tgAdd(a, b int) int { return min(a+b, tgSteps+1) }

// of is template name's steps; one the theme lacks costs nothing here and
// fails when it runs.
func (w *tgWeigh) of(name string) (int, error) {
	if c, ok := w.cost[name]; ok {
		return c, nil
	}
	if w.busy[name] {
		return 0, fmt.Errorf("%s calls itself", name)
	}
	tt := w.t.Lookup(name)
	if tt == nil || tt.Tree == nil {
		return 1, nil
	}
	w.busy[name] = true
	c, err := w.node(tt.Tree.Root)
	w.busy[name] = false
	w.cost[name] = c
	return c, err
}

func (w *tgWeigh) node(n parse.Node) (int, error) {
	switch n := n.(type) {
	case *parse.ListNode:
		c := 0
		for _, x := range n.Nodes {
			d, err := w.node(x)
			if err != nil {
				return 0, err
			}
			c = tgAdd(c, d)
		}
		return c, nil
	case *parse.ActionNode:
		return w.pipe(n.Pipe)
	case *parse.TemplateNode:
		c, err := w.of(n.Name)
		if err != nil {
			return 0, err
		}
		d, err := w.pipe(n.Pipe)
		return tgAdd(1, tgAdd(c, d)), err
	case *parse.IfNode:
		return w.branch(&n.BranchNode, 1)
	case *parse.WithNode:
		return w.branch(&n.BranchNode, 1)
	case *parse.RangeNode:
		if !tgListed(n.Pipe) {
			return 0, errors.New("range goes over a message's lists only (.Fields, .Links, .Questions, $q.Options)")
		}
		return w.branch(&n.BranchNode, tgRangeRuns)
	}
	return 1, nil // text, comments, break, continue
}

// branch is an if, with or range: its pipeline, its body runs times, its
// else.
func (w *tgWeigh) branch(b *parse.BranchNode, runs int) (int, error) {
	p, err := w.pipe(b.Pipe)
	if err != nil {
		return 0, err
	}
	body, err := w.node(b.List)
	if err != nil {
		return 0, err
	}
	c := tgAdd(p, min(body*runs, tgSteps+1))
	if b.ElseList != nil {
		e, err := w.node(b.ElseList)
		if err != nil {
			return 0, err
		}
		c = tgAdd(c, e)
	}
	return c, nil
}

// pipe is a pipeline's steps: a step a command, plus what render and msg
// lay out.
func (w *tgWeigh) pipe(p *parse.PipeNode) (int, error) {
	if p == nil {
		return 0, nil
	}
	c := 0
	for _, cmd := range p.Cmds {
		c = tgAdd(c, 1)
		if id, ok := cmd.Args[0].(*parse.IdentifierNode); ok {
			switch id.Ident {
			case "render":
				s, ok := tgArg(cmd, 1).(*parse.StringNode)
				if !ok {
					return 0, errors.New(`render takes a template's name in quotes: render "name" .`)
				}
				d, err := w.of(s.Text)
				if err != nil {
					return 0, err
				}
				c = tgAdd(c, d)
			case "msg":
				for _, k := range tgAsks {
					d, err := w.of(k)
					if err != nil {
						return 0, err
					}
					c = tgAdd(c, d)
				}
			}
		}
		for _, a := range cmd.Args {
			d, err := w.arg(a)
			if err != nil {
				return 0, err
			}
			c = tgAdd(c, d)
		}
	}
	return c, nil
}

// arg is what an argument runs: a parenthesized pipeline, also under a
// chain ((render "x" .).Field); anything else is a value.
func (w *tgWeigh) arg(a parse.Node) (int, error) {
	switch a := a.(type) {
	case *parse.PipeNode:
		return w.pipe(a)
	case *parse.ChainNode:
		return w.arg(a.Node)
	}
	return 0, nil
}

// tgArg is cmd's argument i, nil past its end.
func tgArg(cmd *parse.CommandNode, i int) parse.Node {
	if i < len(cmd.Args) {
		return cmd.Args[i]
	}
	return nil
}

// tgListed is whether a range's pipeline is a message's own list: a field
// (.Fields) or a variable's (.Options of $q), never a number or a call.
func tgListed(p *parse.PipeNode) bool {
	if p == nil || len(p.Cmds) != 1 || len(p.Cmds[0].Args) != 1 {
		return false
	}
	switch a := p.Cmds[0].Args[0].(type) {
	case *parse.FieldNode:
		return true
	case *parse.VariableNode:
		return len(a.Ident) > 1
	}
	return false
}
