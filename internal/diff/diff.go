// Package diff writes line-based unified diffs of text.
package diff

import (
	"bytes"
	"fmt"
	"strings"
)

// Context is the number of unchanged lines shown around each change.
const Context = 3

// maxCells caps the size of the comparison table; past it, the whole of
// a is shown as replaced by the whole of b.
const maxCells = 16 << 20

// IsBinary reports whether b looks like binary data rather than text.
func IsBinary(b []byte) bool { return bytes.IndexByte(b, 0) >= 0 }

// Unified returns a unified diff turning a into b, headed with the names
// from and to, or "" if they are the same. A nil side is shown as
// /dev/null, as for a file that doesn't exist.
func Unified(from, to string, a, b []byte) string {
	if bytes.Equal(a, b) && (a == nil) == (b == nil) {
		return ""
	}
	if a == nil {
		from = "/dev/null"
	}
	if b == nil {
		to = "/dev/null"
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", from, to)
	if IsBinary(a) || IsBinary(b) {
		out.WriteString("Binary files differ\n")
		return out.String()
	}
	x, y := lines(a), lines(b)
	ops := compare(x, y)
	for _, h := range hunks(ops) {
		writeHunk(&out, h, x, y)
	}
	return out.String()
}

// line is one line of input, with whether it ended in a newline.
type line struct {
	text string
	eol  bool
}

// lines splits b into lines. "\r" stays part of a line, so a change of
// line endings shows up as a change.
func lines(b []byte) []line {
	if len(b) == 0 {
		return nil
	}
	parts := strings.SplitAfter(string(b), "\n")
	if parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	out := make([]line, len(parts))
	for i, p := range parts {
		out[i] = line{text: strings.TrimSuffix(p, "\n"), eol: strings.HasSuffix(p, "\n")}
	}
	return out
}

// op is one step from a to b: keep x[i] (== y[j]), delete x[i] or insert y[j].
type op struct {
	kind byte // ' ', '-' or '+'
	i, j int  // positions in x and y before the step
}

// compare lists the steps turning x into y, keeping a longest common
// subsequence of lines.
func compare(x, y []line) []op {
	n, m := len(x), len(y)
	// Trim the common head and tail, which is most of a typical dotfile.
	pre := 0
	for pre < n && pre < m && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < n-pre && suf < m-pre && x[n-1-suf] == y[m-1-suf] {
		suf++
	}
	var ops []op
	for k := 0; k < pre; k++ {
		ops = append(ops, op{' ', k, k})
	}
	xs, ys := x[pre:n-suf], y[pre:m-suf]
	ops = append(ops, middle(xs, ys, pre)...)
	for k := 0; k < suf; k++ {
		ops = append(ops, op{' ', n - suf + k, m - suf + k})
	}
	return ops
}

func middle(x, y []line, off int) []op {
	n, m := len(x), len(y)
	var ops []op
	if n == 0 || m == 0 || (n+1)*(m+1) > maxCells {
		for i := 0; i < n; i++ {
			ops = append(ops, op{'-', off + i, off})
		}
		for j := 0; j < m; j++ {
			ops = append(ops, op{'+', off + n, off + j})
		}
		return ops
	}
	// lcs[i][j] is the length of the longest common subsequence of x[i:] and y[j:].
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case x[i] == y[j]:
				lcs[i][j] = lcs[i+1][j+1] + 1
			case lcs[i+1][j] >= lcs[i][j+1]:
				lcs[i][j] = lcs[i+1][j]
			default:
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && x[i] == y[j]:
			ops = append(ops, op{' ', off + i, off + j})
			i++
			j++
		case j == m || (i < n && lcs[i+1][j] >= lcs[i][j+1]):
			ops = append(ops, op{'-', off + i, off + j})
			i++
		default:
			ops = append(ops, op{'+', off + i, off + j})
			j++
		}
	}
	return ops
}

// hunks groups the steps into hunks: changes with up to Context unchanged
// lines around them, merging changes that are close together.
func hunks(ops []op) [][]op {
	var out [][]op
	start, end := -1, -1 // the current hunk is ops[start:end]
	for k, o := range ops {
		if o.kind == ' ' {
			continue
		}
		lo, hi := max(k-Context, 0), min(k+Context+1, len(ops))
		if start >= 0 && lo <= end {
			end = max(end, hi)
			continue
		}
		if start >= 0 {
			out = append(out, ops[start:end])
		}
		start, end = lo, hi
	}
	if start >= 0 {
		out = append(out, ops[start:end])
	}
	return out
}

func writeHunk(w *strings.Builder, h []op, x, y []line) {
	oldLen, newLen := 0, 0
	for _, o := range h {
		if o.kind != '+' {
			oldLen++
		}
		if o.kind != '-' {
			newLen++
		}
	}
	oldStart, newStart := h[0].i+1, h[0].j+1
	if oldLen == 0 {
		oldStart--
	}
	if newLen == 0 {
		newStart--
	}
	fmt.Fprintf(w, "@@ -%s +%s @@\n", span(oldStart, oldLen), span(newStart, newLen))
	for _, o := range h {
		var l line
		if o.kind == '+' {
			l = y[o.j]
		} else {
			l = x[o.i]
		}
		w.WriteByte(o.kind)
		w.WriteString(l.text)
		w.WriteByte('\n')
		if !l.eol {
			w.WriteString("\\ No newline at end of file\n")
		}
	}
}

func span(start, n int) string {
	if n == 1 {
		return fmt.Sprint(start)
	}
	return fmt.Sprintf("%d,%d", start, n)
}
