package cli

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/doctor"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
)

// The --json output of list, status and doctor. Field names are part of
// flamconf's interface for scripts: add fields, but don't rename or remove
// them.

func addJSONFlag(cmd *cobra.Command, target *bool) {
	cmd.Flags().BoolVar(target, "json", false, "print the result as JSON, for scripts")
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

type jsonModule struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Platforms   []string `json:"platforms"` // empty: every platform
	Supported   bool     `json:"supported"` // on the --os platform
	Layer       string   `json:"layer,omitempty"`
	Overrides   []string `json:"overrides,omitempty"`
}

func listJSON(reg *registry.Registry, goos string) any {
	mods := []jsonModule{}
	for _, name := range reg.ModuleNames() {
		m := reg.Modules[name]
		jm := jsonModule{
			Name: name, Description: m.Description, Platforms: m.Platforms,
			Supported: m.SupportsOS(goos), Overrides: m.Overrides,
		}
		if jm.Platforms == nil {
			jm.Platforms = []string{}
		}
		if len(reg.Layers) > 1 {
			jm.Layer = m.Layer
		}
		mods = append(mods, jm)
	}
	return struct {
		OS      string       `json:"os"`
		Modules []jsonModule `json:"modules"`
	}{goos, mods}
}

// stateID is a status state as a stable identifier, such as "out-of-date".
func stateID(s install.State) string {
	return strings.ReplaceAll(s.String(), " ", "-")
}

type jsonFile struct {
	Dest     string `json:"dest"`
	State    string `json:"state"`
	Install  string `json:"install"` // "link", "copy" or "once"
	Fallback bool   `json:"fallback,omitempty"`
	Template bool   `json:"template,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

type jsonStatusModule struct {
	Name  string     `json:"name"`
	Error string     `json:"error,omitempty"`
	Files []jsonFile `json:"files"`
}

func statusJSON(reports []moduleReport) any {
	out := struct {
		Modules   []jsonStatusModule `json:"modules"`
		Files     int                `json:"files"`
		Attention int                `json:"attention"`
		Unchecked int                `json:"unchecked"`
	}{Modules: []jsonStatusModule{}}
	for _, r := range reports {
		jm := jsonStatusModule{Name: r.name, Files: []jsonFile{}}
		if r.err != nil {
			jm.Error = r.err.Error()
			out.Unchecked++
		}
		for _, f := range r.files {
			how := f.Install
			if f.Once {
				how = "once"
			}
			jm.Files = append(jm.Files, jsonFile{
				Dest: f.Dest, State: stateID(f.State), Install: how,
				Fallback: f.Fallback, Template: f.Template, Detail: f.Detail,
			})
			out.Files++
			if f.State != install.InSync && f.State != install.Kept {
				out.Attention++
			}
		}
		out.Modules = append(out.Modules, jm)
	}
	return out
}

type jsonFinding struct {
	Severity string   `json:"severity"` // "problem" or "warning"
	Path     string   `json:"path,omitempty"`
	Message  string   `json:"message"`
	Fix      string   `json:"fix,omitempty"`
	Commands []string `json:"commands,omitempty"`
}

type jsonFindings struct {
	Name     string        `json:"name"`
	Findings []jsonFinding `json:"findings"`
}

func findingsJSON(fs []doctor.Finding) []jsonFinding {
	out := []jsonFinding{}
	for _, f := range fs {
		out = append(out, jsonFinding{Severity: f.Severity.String(), Path: f.Path, Message: f.Message, Fix: f.Fix, Commands: f.Commands})
	}
	return out
}
