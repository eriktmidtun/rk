package core

import (
	"fmt"
	"strings"
)

type DiffOp byte

const (
	DiffKeep   DiffOp = ' '
	DiffRemove DiffOp = '-'
	DiffAdd    DiffOp = '+'
	DiffHunk   DiffOp = '@'
)

type DiffLine struct {
	Op   DiffOp
	Text string
}

// Diff compares two files line by line, like git diff: changed lines with up to context
// unchanged lines around them, and a @@ header before each hunk. It returns nothing when the
// files are equal.
func Diff(old, new string, context int) []DiffLine {
	a, b := splitLines(old), splitLines(new)
	// lcs[i][j] is the length of the longest common subsequence of a[i:] and b[j:].
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	type edit struct {
		op         DiffOp
		text       string
		oldN, newN int // 1-based line numbers before this line
	}
	var edits []edit
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			edits = append(edits, edit{DiffKeep, a[i], i, j})
			i, j = i+1, j+1
		case i < len(a) && (j == len(b) || lcs[i+1][j] >= lcs[i][j+1]):
			edits = append(edits, edit{DiffRemove, a[i], i, j})
			i++
		default:
			edits = append(edits, edit{DiffAdd, b[j], i, j})
			j++
		}
	}

	var out []DiffLine
	for start := 0; start < len(edits); {
		first := start
		for first < len(edits) && edits[first].op == DiffKeep {
			first++
		}
		if first == len(edits) {
			break
		}
		// Grow the hunk while the next change is within 2*context unchanged lines.
		last := first
		for k := first; k < len(edits); k++ {
			if edits[k].op != DiffKeep {
				last = k
			} else if k-last > 2*context {
				break
			}
		}
		from, to := max(0, first-context), min(len(edits), last+context+1)
		oldLen, newLen := 0, 0
		for _, e := range edits[from:to] {
			if e.op != DiffAdd {
				oldLen++
			}
			if e.op != DiffRemove {
				newLen++
			}
		}
		out = append(out, DiffLine{DiffHunk, fmt.Sprintf("@@ -%s +%s @@", span(edits[from].oldN, oldLen), span(edits[from].newN, newLen))})
		for _, e := range edits[from:to] {
			out = append(out, DiffLine{e.op, e.text})
		}
		start = to
	}
	return out
}

func span(before, n int) string {
	if n == 0 {
		return fmt.Sprintf("%d,0", before)
	}
	if n == 1 {
		return fmt.Sprint(before + 1)
	}
	return fmt.Sprintf("%d,%d", before+1, n)
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
