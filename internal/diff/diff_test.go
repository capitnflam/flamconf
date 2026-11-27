package diff

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func TestUnified(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b []byte
		want string
	}{
		{"same", []byte("a\n"), []byte("a\n"), ""},
		{"both empty", []byte{}, []byte{}, ""},
		{
			name: "one line changed",
			a:    []byte("1\n2\n3\n4\n5\n6\n7\n8\n9\n"),
			b:    []byte("1\n2\n3\n4\nfive\n6\n7\n8\n9\n"),
			want: "--- a\n+++ b\n@@ -2,7 +2,7 @@\n 2\n 3\n 4\n-5\n+five\n 6\n 7\n 8\n",
		},
		{
			name: "far apart changes make two hunks",
			a:    []byte("x\n1\n2\n3\n4\n5\n6\n7\n8\ny\n"),
			b:    []byte("X\n1\n2\n3\n4\n5\n6\n7\n8\nY\n"),
			want: "--- a\n+++ b\n@@ -1,4 +1,4 @@\n-x\n+X\n 1\n 2\n 3\n@@ -7,4 +7,4 @@\n 6\n 7\n 8\n-y\n+Y\n",
		},
		{
			name: "new file",
			a:    nil,
			b:    []byte("a\nb\n"),
			want: "--- /dev/null\n+++ b\n@@ -0,0 +1,2 @@\n+a\n+b\n",
		},
		{
			name: "removed file",
			a:    []byte("a\n"),
			b:    nil,
			want: "--- a\n+++ /dev/null\n@@ -1 +0,0 @@\n-a\n",
		},
		{
			name: "missing final newline",
			a:    []byte("a\nb"),
			b:    []byte("a\nb\n"),
			want: "--- a\n+++ b\n@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+b\n",
		},
		{
			name: "line endings",
			a:    []byte("a\r\n"),
			b:    []byte("a\n"),
			want: "--- a\n+++ b\n@@ -1 +1 @@\n-a\r\n+a\n",
		},
		{
			name: "insertion",
			a:    []byte("a\nc\n"),
			b:    []byte("a\nb\nc\n"),
			want: "--- a\n+++ b\n@@ -1,2 +1,3 @@\n a\n+b\n c\n",
		},
		{
			name: "binary",
			a:    []byte("a\x00"),
			b:    []byte("b\x00"),
			want: "--- a\n+++ b\nBinary files differ\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Unified("a", "b", tc.a, tc.b); got != tc.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}

// TestUnifiedApplies checks that the hunks of random diffs turn a into b.
func TestUnifiedApplies(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	gen := func() []byte {
		var b strings.Builder
		for i, n := 0, r.Intn(30); i < n; i++ {
			b.WriteString(string(rune('a' + r.Intn(4))))
			b.WriteByte('\n')
		}
		return []byte(b.String())
	}
	for k := 0; k < 500; k++ {
		a, b := gen(), gen()
		d := Unified("a", "b", a, b)
		if got := apply(t, string(a), d); got != string(b) {
			t.Fatalf("a=%q b=%q\ndiff:\n%s\napplied: %q", a, b, d, got)
		}
	}
}

// apply applies a diff of newline-terminated lines to a.
func apply(t *testing.T, a, d string) string {
	t.Helper()
	if d == "" {
		return a
	}
	old := strings.SplitAfter(a, "\n")
	old = old[:len(old)-1]
	var out []string
	pos := 0
	for _, l := range strings.SplitAfter(d, "\n")[2:] {
		switch {
		case l == "":
		case strings.HasPrefix(l, "@@"):
			var oldStart, oldLen, newStart, newLen int
			if _, err := sscanHunk(l, &oldStart, &oldLen, &newStart, &newLen); err != nil {
				t.Fatalf("bad hunk header %q: %v", l, err)
			}
			start := oldStart - 1
			if oldLen == 0 {
				start = oldStart
			}
			out = append(out, old[pos:start]...)
			pos = start
		case l[0] == ' ':
			out = append(out, old[pos])
			pos++
		case l[0] == '-':
			pos++
		case l[0] == '+':
			out = append(out, l[1:])
		}
	}
	out = append(out, old[pos:]...)
	return strings.Join(out, "")
}

// sscanHunk reads "@@ -os[,ol] +ns[,nl] @@".
func sscanHunk(l string, oldStart, oldLen, newStart, newLen *int) (int, error) {
	f := strings.Fields(l)
	if len(f) < 4 {
		return 0, fmt.Errorf("short header")
	}
	read := func(s string, start, n *int) error {
		*n = 1
		if a, b, ok := strings.Cut(s, ","); ok {
			_, err := fmt.Sscanf(a+" "+b, "%d %d", start, n)
			return err
		}
		_, err := fmt.Sscanf(s, "%d", start)
		return err
	}
	if err := read(f[1][1:], oldStart, oldLen); err != nil {
		return 0, err
	}
	return 4, read(f[2][1:], newStart, newLen)
}
