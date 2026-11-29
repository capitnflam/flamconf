package render

import (
	"sort"
	"text/template"
	"text/template/parse"
)

// Fields are the top-level fields a template can use, such as {{ .OS }}.
var Fields = []string{"OS", "Arch", "Hostname", "User", "Home", "ConfigDir", "Distro", "DistroLike", "Module", "Vars"}

// Refs is what a template refers to, found without rendering it.
type Refs struct {
	// Vars are the module variables used as {{ .Vars.name }}, sorted.
	Vars []string
	// Unknown are top-level fields templates don't have, such as "Foo" for
	// {{ .Foo }}, sorted.
	Unknown []string
	// Partial is true when the template may use variables in ways Vars
	// doesn't list: it uses .Vars as a whole (as in {{ index .Vars "x" }}),
	// passes data to templates it defines, or includes a template whose
	// path isn't written out.
	Partial bool
	// Includes are the registry paths of the templates it includes with
	// {{ include "path" . }}, sorted.
	Includes []string
}

// Inspect parses a file template, or a destination when dest is true, and
// reports what it refers to. A template that doesn't parse is an error.
func Inspect(name, text string, dest bool) (Refs, error) {
	fm := template.FuncMap{"env": funcs["env"], "secret": func(string) string { return "" }, "include": func(string, any) string { return "" }}
	if dest {
		fm = destFuncs
	}
	t, err := template.New(name).Funcs(withHelpers(fm)).Parse(text)
	if err != nil {
		return Refs{}, err
	}
	w := walker{vars: map[string]bool{}, unknown: map[string]bool{}, includes: map[string]bool{}}
	for _, at := range t.Templates() {
		if at.Tree == nil || at.Tree.Root == nil {
			continue
		}
		if at.Name() != name {
			// Called with whatever data the caller passes, so its dot and
			// $ aren't known.
			w.partial = true
			continue
		}
		w.list(at.Tree.Root, 0)
	}
	return Refs{Vars: keys(w.vars), Unknown: keys(w.unknown), Partial: w.partial, Includes: keys(w.includes)}, nil
}

// walker collects references. depth counts the with and range blocks around
// a node: inside them, dot is no longer the template's data.
type walker struct {
	vars, unknown, includes map[string]bool
	partial                 bool
}

func (w *walker) list(l *parse.ListNode, depth int) {
	if l == nil {
		return
	}
	for _, n := range l.Nodes {
		w.node(n, depth)
	}
}

func (w *walker) node(n parse.Node, depth int) {
	switch n := n.(type) {
	case *parse.ActionNode:
		w.pipe(n.Pipe, depth)
	case *parse.IfNode:
		w.pipe(n.Pipe, depth)
		w.list(n.List, depth)
		w.list(n.ElseList, depth)
	case *parse.WithNode:
		w.pipe(n.Pipe, depth)
		w.list(n.List, depth+1)
		w.list(n.ElseList, depth)
	case *parse.RangeNode:
		w.pipe(n.Pipe, depth)
		w.list(n.List, depth+1)
		w.list(n.ElseList, depth)
	case *parse.TemplateNode:
		if n.Pipe != nil {
			w.partial = true
		}
		w.pipe(n.Pipe, depth)
	case *parse.PipeNode:
		w.pipe(n, depth)
	case *parse.CommandNode:
		if len(n.Args) > 0 {
			if id, ok := n.Args[0].(*parse.IdentifierNode); ok && id.Ident == "include" {
				if len(n.Args) > 1 {
					if s, ok := n.Args[1].(*parse.StringNode); ok {
						w.includes[s.Text] = true
					} else {
						w.partial = true
					}
				}
			}
		}
		for _, a := range n.Args {
			w.node(a, depth)
		}
	case *parse.ChainNode:
		w.node(n.Node, depth)
	case *parse.FieldNode:
		if depth == 0 {
			w.field(n.Ident)
		}
	case *parse.VariableNode:
		if len(n.Ident) > 1 && n.Ident[0] == "$" {
			w.field(n.Ident[1:])
		}
	}
}

func (w *walker) pipe(p *parse.PipeNode, depth int) {
	if p == nil {
		return
	}
	for _, c := range p.Cmds {
		w.node(c, depth)
	}
}

// field records a reference to the template data's field path, such as
// ["Vars", "editor"].
func (w *walker) field(ident []string) {
	switch {
	case ident[0] == "Vars" && len(ident) == 1:
		w.partial = true
	case ident[0] == "Vars":
		w.vars[ident[1]] = true
	case !isField(ident[0]):
		w.unknown[ident[0]] = true
	}
}

func isField(name string) bool {
	for _, f := range Fields {
		if f == name {
			return true
		}
	}
	return false
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
