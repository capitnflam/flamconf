package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadInstallFile(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    map[string]ModuleConfig
		wantErr string
	}{
		{
			name: "modules with and without answers",
			content: "modules:\n" +
				"  git:\n    vars:\n      email: me@example.com\n      sign: true\n" +
				"  nvim:\n",
			want: map[string]ModuleConfig{
				"git":  {Vars: map[string]any{"email": "me@example.com", "sign": true}},
				"nvim": {},
			},
		},
		{
			name:    "CRLF line endings",
			content: "modules:\r\n  nvim: {}\r\n",
			want:    map[string]ModuleConfig{"nvim": {}},
		},
		{name: "empty", content: "", wantErr: "file is empty"},
		{name: "no modules", content: "modules: {}\n", wantErr: "no modules listed"},
		{name: "unknown field", content: "module:\n  git:\n", wantErr: "field module not found"},
		{name: "unknown module field", content: "modules:\n  git:\n    var:\n      email: x\n", wantErr: "field var not found"},
		{name: "list value", content: "modules:\n  git:\n    vars:\n      email: [a, b]\n", wantErr: `git variable "email" must be a single value`},
		{name: "empty value", content: "modules:\n  git:\n    vars:\n      email:\n", wantErr: `git variable "email" has no value`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "machine.yaml")
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := LoadInstallFile(path)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Modules, tc.want) {
				t.Errorf("got %#v, want %#v", got.Modules, tc.want)
			}
		})
	}
}

func TestLoadInstallFileMissing(t *testing.T) {
	if _, err := LoadInstallFile(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Error("expected an error for a missing file")
	}
}
