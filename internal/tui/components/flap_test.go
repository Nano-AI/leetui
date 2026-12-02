package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestFlapFallsBackToPlainTextWhenLetterspacingDoesNotFit(t *testing.T) {
	f := NewFlap(1, "time limit exceeded", lipgloss.Color("#FFFFFF"))
	for _, tc := range []struct {
		width int
		want  string
	}{
		{37, "T I M E   L I M I T   E X C E E D E D"},
		{34, "TIME LIMIT EXCEEDED"},
		{10, "TIME LIMIT"},
	} {
		out := f.View(tc.width)
		if strings.Contains(out, "\n") || ansi.StringWidth(out) != tc.width {
			t.Errorf("width %d: rendered %q, want one line exactly %d cells", tc.width, out, tc.width)
		}
		if got := strings.TrimRight(ansi.Strip(out), " "); got != tc.want {
			t.Errorf("width %d: shows %q, want %q", tc.width, got, tc.want)
		}
	}
}
