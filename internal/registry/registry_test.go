package registry

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const exampleRegistry = "../../examples/registry"

func TestLoadExample(t *testing.T) {
	reg, err := Load(exampleRegistry)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Name != "example" {
		t.Errorf("Name = %q, want example", reg.Name)
	}
	if got, want := strings.Join(reg.ModuleNames(), ","), "git,npm,nvim,zsh"; got != want {
		t.Errorf("ModuleNames = %s, want %s", got, want)
	}

	zsh, err := reg.Module("zsh")
	if err != nil {
		t.Fatal(err)
	}
	if !zsh.SupportsOS("linux") || zsh.SupportsOS("windows") {
		t.Errorf("zsh platforms = %v", zsh.Platforms)
	}
	if len(zsh.Files) != 5 {
		t.Fatalf("zsh has %d files, want 5", len(zsh.Files))
	}
	if d, ok := zsh.Files[3].DestFor("darwin", "arm64"); !ok || d != "~/.config/zsh/brew.zsh" {
		t.Errorf("zsh brew dest on darwin/arm64 = %q, %v", d, ok)
	}
	if _, ok := zsh.Files[3].DestFor("darwin", "amd64"); ok {
		t.Error("the arm64 brew file should not apply on darwin/amd64")
	}
	if zsh.Files[0].EffectiveMode() != ModeManaged || zsh.Files[2].EffectiveMode() != ModeOnce {
		t.Errorf("modes = %q, %q", zsh.Files[0].EffectiveMode(), zsh.Files[2].EffectiveMode())
	}
	if info, err := os.Stat(zsh.SourcePath(zsh.Files[1])); err != nil || !info.IsDir() {
		t.Errorf("zsh.d should resolve to a folder: %v", err)
	}
	if run, ok := zsh.Commands[0].Run.For("darwin"); !ok || run != "brew install zsh" {
		t.Errorf("darwin command = %q, %v", run, ok)
	}
	if _, ok := zsh.Commands[0].Run.For("windows"); ok {
		t.Error("zsh command should not apply on windows")
	}

	if got := strings.Join(zsh.ToolsFor("linux"), ","); got != "zsh" {
		t.Errorf("zsh tools on linux = %q, want zsh", got)
	}

	nvim, _ := reg.Module("nvim")
	if got := strings.Join(nvim.ToolsFor("windows"), ","); got != "nvim" {
		t.Errorf("nvim tools on windows = %q, want nvim", got)
	}
	if d, ok := nvim.Files[0].Dest.For("windows"); !ok || !strings.Contains(d, "LOCALAPPDATA") {
		t.Errorf("nvim windows dest = %q, %v", d, ok)
	}
	git, _ := reg.Module("git")
	if got := git.Files[0].EffectiveInstall(); got != InstallCopy {
		t.Errorf("git gitconfig install = %q, want %q", got, InstallCopy)
	}
	if got := zsh.Files[0].EffectiveInstall(); got != InstallLink {
		t.Errorf("zsh zshrc install = %q, want %q", got, InstallLink)
	}
	for _, goos := range Platforms {
		if d, ok := git.Files[0].Dest.For(goos); !ok || d != "~/.gitconfig" {
			t.Errorf("git dest on %s = %q, %v", goos, d, ok)
		}
	}
}

func TestModuleNotFound(t *testing.T) {
	reg, err := Load(exampleRegistry)
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.Module("emacs")
	if err == nil || !strings.Contains(err.Error(), "git, npm, nvim, zsh") {
		t.Errorf("error = %v, want it to list available modules", err)
	}
}

func TestLoadNotARegistry(t *testing.T) {
	_, err := Load(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "not a flamconf registry") {
		t.Errorf("error = %v", err)
	}
}

// writeRegistry builds a registry in a temp folder from a map of
// slash-separated paths to file contents.
func writeRegistry(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, content := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestValidationReportsEveryProblem(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "description: no name\n",
		"bad/module.yaml": `name: Bad Name
platforms: [linux, beos]
requires: [ghost]
variables:
  x: {}
files:
  - src: missing.txt
    dest: ~/x
    mode: sometimes
    install: hardlink
  - src: ../escape
    dest:
      plan9: /x
tools:
  - ""
  - {beos: be}
commands:
  - description: nothing to run
`,
		"dup1/module.yaml":  "name: same\nfiles: [{src: a, dest: ~/a}]\n",
		"dup1/a":            "a",
		"dup2/module.yaml":  "name: same\nfiles: [{src: a, dest: ~/a}]\n",
		"dup2/a":            "a",
		"empty/module.yaml": "name: empty\n",
	})
	_, err := Load(root)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	msg := err.Error()
	for _, want := range []string{
		"registry.yaml: name is required",
		`name "Bad Name" must be lowercase`,
		`unknown platform "beos"`,
		"variables.x: prompt is required",
		`src "missing.txt" not found`,
		`unknown mode "sometimes"`,
		`unknown install "hardlink"`,
		`src "../escape" must stay inside`,
		`files[1].dest: unknown platform "plan9"`,
		"tools[0]: a program name is required",
		`tools[1]: unknown platform "beos"`,
		"commands[0]: run is required",
		`module name "same" already used`,
		"empty/module.yaml: files: at least one file is required",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing problem %q in:\n%s", want, msg)
		}
	}
}

func TestEffectiveInstall(t *testing.T) {
	for _, tc := range []struct {
		mode, install, want string
	}{
		{"", "", InstallLink},
		{ModeManaged, InstallLink, InstallLink},
		{ModeManaged, InstallCopy, InstallCopy},
		{"", InstallCopy, InstallCopy},
		{ModeOnce, "", InstallCopy},
		{ModeOnce, InstallCopy, InstallCopy},
	} {
		f := File{Mode: tc.mode, Install: tc.install}
		if got := f.EffectiveInstall(); got != tc.want {
			t.Errorf("mode %q, install %q: got %q, want %q", tc.mode, tc.install, got, tc.want)
		}
	}
}

func TestOnceFileCannotBeLinked(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": "name: a\nfiles: [{src: f, dest: ~/f, mode: once, install: link}]\n",
		"a/f":           "",
	})
	_, err := Load(root)
	if err == nil || !strings.Contains(err.Error(), "once files are always copies") {
		t.Errorf("error = %v", err)
	}
}

func TestUnknownRequirement(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": "name: a\nrequires: [ghost]\nfiles: [{src: f, dest: ~/f}]\n",
		"a/f":           "",
	})
	_, err := Load(root)
	if err == nil || !strings.Contains(err.Error(), `requires unknown module "ghost"`) {
		t.Errorf("error = %v", err)
	}
}

func TestRequireLoops(t *testing.T) {
	for _, tc := range []struct {
		name     string
		requires map[string]string
		want     []string
	}{
		{
			name:     "no loop",
			requires: map[string]string{"a": "[b, c]", "b": "[c]", "c": "[]"},
		},
		{
			name:     "two modules",
			requires: map[string]string{"a": "[b]", "b": "[a]"},
			want:     []string{"loop: a -> b -> a"},
		},
		{
			name:     "three modules, reported once",
			requires: map[string]string{"x": "[y]", "y": "[z]", "z": "[x]", "w": "[y]"},
			want:     []string{"loop: x -> y -> z -> x"},
		},
		{
			name:     "two separate loops",
			requires: map[string]string{"a": "[b]", "b": "[a]", "c": "[d]", "d": "[c]"},
			want:     []string{"loop: a -> b -> a", "loop: c -> d -> c"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"registry.yaml": "name: r\n"}
			for name, deps := range tc.requires {
				files[name+"/module.yaml"] = "name: " + name + "\nrequires: " + deps + "\nfiles: [{src: f, dest: ~/f}]\n"
				files[name+"/f"] = ""
			}
			_, err := Load(writeRegistry(t, files))
			if len(tc.want) == 0 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("error = %v, want a ValidationError", err)
			}
			var loops []string
			for _, p := range verr.Problems {
				if strings.Contains(p, "loop") {
					loops = append(loops, p)
				}
			}
			if len(loops) != len(tc.want) {
				t.Fatalf("loop problems = %q, want %q", loops, tc.want)
			}
			for i, w := range tc.want {
				if !strings.HasSuffix(loops[i], w) {
					t.Errorf("problem %d = %q, want it to end with %q", i, loops[i], w)
				}
			}
		})
	}
}

func TestUnknownFieldIsRejected(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": "name: a\nfiels: []\n",
	})
	_, err := Load(root)
	if err == nil || !strings.Contains(err.Error(), "fiels") {
		t.Errorf("error = %v, want unknown field reported", err)
	}
}

func TestFoldersWithoutManifestAreIgnored(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml":  "name: r\n",
		"docs/README.md": "not a module",
		".git/config":    "",
		"a/module.yaml":  "name: a\nfiles: [{src: f, dest: ~/f}]\n",
		"a/f":            "",
	})
	reg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(reg.ModuleNames(), ","); got != "a" {
		t.Errorf("modules = %s, want a", got)
	}
}

func TestInstallOrder(t *testing.T) {
	reg := &Registry{Name: "r", Modules: map[string]*Module{}}
	for name, deps := range map[string][]string{
		"a": nil, "b": {"a"}, "c": {"b", "a"}, "x": {"y"}, "y": {"z"}, "z": {"x"},
	} {
		reg.Modules[name] = &Module{Name: name, Requires: deps}
	}
	for _, tc := range []struct {
		names   []string
		want    string
		wantErr string
	}{
		{names: []string{"a"}, want: "a"},
		{names: []string{"c"}, want: "a,b,c"},
		{names: []string{"b", "c", "a"}, want: "a,b,c"},
		{names: []string{"x"}, wantErr: "loop: x -> y -> z -> x"},
		{names: []string{"nope"}, wantErr: `no module "nope"`},
	} {
		t.Run(strings.Join(tc.names, ","), func(t *testing.T) {
			mods, err := reg.InstallOrder(tc.names)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range mods {
				got = append(got, m.Name)
			}
			if strings.Join(got, ",") != tc.want {
				t.Errorf("order = %v, want %s", got, tc.want)
			}
		})
	}
}

func TestFileWhen(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": `name: a
files:
  - src: f
    dest: ~/any
  - src: f
    dest: ~/mac-arm
    when: {os: darwin, arch: arm64}
  - src: f
    dest: ~/unix
    when:
      os: [linux, darwin]
  - src: f
    dest:
      linux: ~/linux-x86
    when: {arch: [amd64, "386"]}
`,
		"a/f": "",
	})
	r, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	m, err := r.Module("a")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		goos, goarch string
		want         []string
	}{
		{"linux", "amd64", []string{"~/any", "~/unix", "~/linux-x86"}},
		{"linux", "arm64", []string{"~/any", "~/unix"}},
		{"darwin", "arm64", []string{"~/any", "~/mac-arm", "~/unix"}},
		{"darwin", "amd64", []string{"~/any", "~/unix"}},
		{"windows", "386", []string{"~/any"}},
	} {
		var got []string
		for _, f := range m.Files {
			if d, ok := f.DestFor(tc.goos, tc.goarch); ok {
				got = append(got, d)
			}
		}
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("%s/%s: got %v, want %v", tc.goos, tc.goarch, got, tc.want)
		}
	}
	if s := m.Files[1].When.String(); s != "os darwin, arch arm64" {
		t.Errorf("When.String() = %q", s)
	}
	if !m.Files[0].When.IsZero() || m.Files[2].When.IsZero() {
		t.Error("IsZero wrong")
	}
}

func TestFileWhenValidation(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": `name: a
files:
  - src: f
    dest: ~/f
    when: {os: [linux, macos], arch: x86_64}
`,
		"a/f": "",
	})
	_, err := Load(root)
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{
		`files[0].when.os: unknown platform "macos"`,
		`files[0].when.arch: unknown architecture "x86_64"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in:\n%s", want, err)
		}
	}

	root = writeRegistry(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": "name: a\nfiles: [{src: f, dest: ~/f, when: {os: {linux: yes}}}]\n",
		"a/f":           "",
	})
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "expected a string or a list of strings") {
		t.Errorf("error = %v", err)
	}
}

func TestSourceFiles(t *testing.T) {
	reg, err := Load(exampleRegistry)
	if err != nil {
		t.Fatal(err)
	}
	zsh, err := reg.Module("zsh")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		goos, goarch string
		want         []string
	}{
		{"linux", "amd64", []string{"zshrc.tmpl", "zsh.d/aliases.zsh", "zsh.d/ls.zsh.tmpl", "zshrc.user"}},
		{"darwin", "arm64", []string{"zshrc.tmpl", "zsh.d/aliases.zsh", "zsh.d/ls.zsh.tmpl", "zshrc.user", "brew/arm64.zsh"}},
	} {
		got, err := zsh.SourceFiles(tc.goos, tc.goarch)
		if err != nil {
			t.Fatal(err)
		}
		var rel []string
		for _, p := range got {
			r, err := filepath.Rel(zsh.Dir, p)
			if err != nil {
				t.Fatal(err)
			}
			rel = append(rel, filepath.ToSlash(r))
		}
		if strings.Join(rel, " ") != strings.Join(tc.want, " ") {
			t.Errorf("%s/%s: SourceFiles = %v, want %v", tc.goos, tc.goarch, rel, tc.want)
		}
	}
}

func TestSourceFilesListsSharedSourceOnce(t *testing.T) {
	m := &Module{Name: "m", Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(m.Dir, "rc"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m.Files = []File{
		{Src: "rc", Dest: PerOS{All: "~/.rc", isSet: true}},
		{Src: "rc", Dest: PerOS{All: "~/.rc2", isSet: true}},
	}
	got, err := m.SourceFiles("linux", "amd64")
	if err != nil || len(got) != 1 {
		t.Errorf("SourceFiles = %v, %v", got, err)
	}
}
