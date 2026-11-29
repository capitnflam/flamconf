package doctor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

// Group is the findings about one module, or about the registry as a whole.
type Group struct {
	// Name is the module's name, or "registry".
	Name     string
	Findings []Finding
}

// Lint checks the registry at root for its authors, without installing
// anything. A registry that doesn't load gives one "registry" group with
// each validation problem. Otherwise each module gets a group, which reports:
//
//   - templates and destinations that don't parse (problems)
//   - template references to variables the module doesn't declare, or to
//     fields templates don't have (problems)
//   - variables no template or destination uses, and shared variables no
//     module uses (warnings)
//   - file entries with no dest for a platform the module supports, and
//     entries whose when.os leaves no platform to install on (warnings)
//
// Finding paths are relative to root, with slashes. Several roots are
// stacked as layers (see registry.LoadLayers), and only the modules that
// win are checked, each against its own layer, with its group named
// "module (layer)".
func Lint(roots ...string) ([]Group, error) {
	reg, err := registry.LoadLayers(roots)
	var invalid *registry.ValidationError
	if errors.As(err, &invalid) {
		g := Group{Name: "registry"}
		for _, p := range invalid.Problems {
			g.Findings = append(g.Findings, Finding{Severity: Problem, Message: p})
		}
		return []Group{g}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Group
	if g := lintShared(reg); len(g.Findings) > 0 {
		out = append(out, g)
	}
	for _, name := range reg.ModuleNames() {
		m := reg.Modules[name]
		g := Group{Name: name, Findings: lintModule(m.Root, m)}
		if len(reg.Layers) > 1 {
			g.Name += " (" + m.Layer + ")"
		}
		out = append(out, g)
	}
	return out, nil
}

func lintModule(root string, m *registry.Module) []Finding {
	l := linter{root: root, m: m, used: map[string]bool{}}
	manifest := path.Join(filepath.Base(m.Dir), registry.ModuleFile)
	platforms := m.Platforms
	if len(platforms) == 0 {
		platforms = registry.Platforms
	}
	for i, f := range m.Files {
		where := fmt.Sprintf("files[%d] (%s)", i, f.Src)
		for _, raw := range destValues(f.Dest) {
			l.inspect(manifest, where+".dest", raw, true)
		}
		l.templates(f)

		var on, missing []string
		for _, goos := range platforms {
			if !(registry.When{OS: f.When.OS}).Matches(goos, "") {
				continue
			}
			on = append(on, goos)
			if _, ok := f.Dest.For(goos); !ok {
				missing = append(missing, goos)
			}
		}
		switch {
		case len(on) == 0:
			l.add(Finding{
				Severity: Warning, Path: manifest,
				Message: fmt.Sprintf("%s: when.os matches none of the module's platforms (%s), so it is never installed", where, strings.Join(platforms, ", ")),
				Fix:     "fix when.os or the module's platforms, or remove the entry",
			})
		case len(missing) > 0 && len(f.When.OS) == 0:
			list := strings.Join(missing, ", ")
			l.add(Finding{
				Severity: Warning, Path: manifest,
				Message: fmt.Sprintf("%s: no dest for %s, so it isn't installed there", where, list),
				Fix:     fmt.Sprintf("add a dest for %s, or list the platforms it is for in when.os to say it's on purpose", list),
			})
		case len(missing) > 0:
			list := strings.Join(missing, ", ")
			l.add(Finding{
				Severity: Warning, Path: manifest,
				Message: fmt.Sprintf("%s: when.os includes %s, but dest has nothing for it", where, list),
				Fix:     fmt.Sprintf("add a dest for %s, or take it out of when.os", list),
			})
		}
	}

	for _, n := range sortedVarNames(m.Variables) {
		for _, d := range defaultTemplates(m.Variables[n]) {
			l.inspect(manifest, "variables."+n+".default", d, true)
		}
	}

	if !l.partial {
		names := make([]string, 0, len(m.Variables))
		for n := range m.Variables {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if !l.used[n] {
				l.add(Finding{
					Severity: Warning, Path: manifest,
					Message: fmt.Sprintf("variables.%s: no template or dest uses it", n),
					Fix:     fmt.Sprintf("remove it, or use it as {{ .Vars.%s }}", n),
				})
			}
		}
		for i, n := range m.Uses {
			if !l.used[n] {
				l.add(Finding{
					Severity: Warning, Path: manifest,
					Message: fmt.Sprintf("uses[%d]: no template or dest uses the shared variable %s", i, n),
					Fix:     fmt.Sprintf("remove it from uses, or use it as {{ .Vars.%s }}", n),
				})
			}
		}
	}
	return l.findings
}

type linter struct {
	root     string
	m        *registry.Module
	used     map[string]bool
	partial  bool
	findings []Finding
	included map[string]bool // registry paths already inspected through include
}

func (l *linter) add(f Finding) { l.findings = append(l.findings, f) }

// templates inspects the templates among a file entry's sources.
func (l *linter) templates(f registry.File) {
	src := l.m.SourcePath(f)
	info, err := os.Stat(src)
	if err != nil {
		return // reported by registry validation
	}
	if !info.IsDir() {
		if render.IsTemplate(src) {
			l.inspectFile(src)
		}
		return
	}
	err = l.m.WalkTree(f, src, func(p, _ string, _ fs.FileInfo) error {
		if render.IsTemplate(p) {
			l.inspectFile(p)
		}
		return nil
	})
	if err != nil {
		l.add(Finding{Severity: Problem, Path: l.rel(src), Message: fmt.Sprintf("can't read: %v", err)})
	}
}

func (l *linter) inspectFile(p string) {
	rel := l.rel(p)
	text, err := os.ReadFile(p)
	if err != nil {
		l.add(Finding{Severity: Problem, Path: rel, Message: fmt.Sprintf("can't read: %v", err)})
		return
	}
	l.inspect(rel, "", string(text), false)
}

// inspect checks one template, found at p (and, within it, at where).
func (l *linter) inspect(p, where, text string, dest bool) {
	name := path.Base(p)
	prefix := ""
	if where != "" {
		name, prefix = where, where+": "
	}
	refs, err := render.Inspect(name, text, dest)
	if err != nil {
		l.add(Finding{Severity: Problem, Path: p, Message: prefix + err.Error()})
		return
	}
	if refs.Partial {
		l.partial = true
	}
	for _, inc := range refs.Includes {
		l.include(p, prefix, inc)
	}
	for _, v := range refs.Vars {
		l.used[v] = true
		_, own := l.m.Variables[v]
		_, shared := l.m.Shared[v]
		if !own && !shared {
			l.add(Finding{
				Severity: Problem, Path: p,
				Message: fmt.Sprintf("%suses .Vars.%s, which the module doesn't declare", prefix, v),
				Fix:     fmt.Sprintf("add %s under variables in module.yaml (or under uses, for a shared variable), or fix the name", v),
			})
		}
	}
	for _, u := range refs.Unknown {
		fields := make([]string, len(render.Fields))
		for i, f := range render.Fields {
			fields[i] = "." + f
		}
		l.add(Finding{
			Severity: Problem, Path: p,
			Message: fmt.Sprintf("%suses .%s, which templates don't have (they have %s)", prefix, u, strings.Join(fields, ", ")),
		})
	}
}

func (l *linter) rel(p string) string {
	if r, err := filepath.Rel(l.root, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

// destValues returns every value a dest can take, in platform order.
func destValues(d registry.PerOS) []string {
	if d.ByOS == nil {
		if d.All == "" {
			return nil
		}
		return []string{d.All}
	}
	var out []string
	for _, goos := range registry.Platforms {
		if v := d.ByOS[goos]; v != "" {
			out = append(out, v)
		}
	}
	return out
}

// include checks a template that p includes, once, as if it were the
// module's own: it is rendered with the module's data.
func (l *linter) include(p, prefix, inc string) {
	if l.included == nil {
		l.included = map[string]bool{}
	}
	if l.included[inc] {
		return
	}
	l.included[inc] = true
	full, err := render.IncludePath(l.root, inc)
	if err != nil {
		l.add(Finding{Severity: Problem, Path: p, Message: prefix + err.Error()})
		return
	}
	l.inspectFile(full)
}

// lintShared warns about the registry's shared variables that no module
// lists in uses.
func lintShared(reg *registry.Registry) Group {
	g := Group{Name: "registry"}
	used := map[string]bool{}
	for _, m := range reg.Modules {
		for _, u := range m.Uses {
			used[u] = true
		}
	}
	names := make([]string, 0, len(reg.Variables))
	for n := range reg.Variables {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if !used[n] {
			g.Findings = append(g.Findings, Finding{
				Severity: Warning, Path: registry.ManifestFile,
				Message: fmt.Sprintf("variables.%s: no module uses it", n),
				Fix:     "remove it, or list it under uses in the modules that need it",
			})
		}
	}
	return g
}

func sortedVarNames(vars map[string]registry.Variable) []string {
	names := make([]string, 0, len(vars))
	for n := range vars {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// defaultTemplates returns a variable's defaults that are templates, one per
// platform for a default set by platform.
func defaultTemplates(v registry.Variable) []string {
	values := []any{v.Default}
	if m, ok := v.Default.(map[string]any); ok {
		values = nil
		for _, p := range registry.Platforms {
			values = append(values, m[p])
		}
	}
	var out []string
	for _, d := range values {
		if registry.IsTemplateDefault(d) {
			out = append(out, d.(string))
		}
	}
	return out
}
