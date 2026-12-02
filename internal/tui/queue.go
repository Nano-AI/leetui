package tui

import (
	"fmt"
	"strings"

	"github.com/Nano-AI/leetui/internal/tui/components"
	"github.com/Nano-AI/leetui/internal/tui/theme"
)

func (m Model) verdictCell(s queueItem, w int) string {
	if !m.celebrate.active() || m.celebrate.flapID != s.flap.ID || s.flap.Flipping() {
		return s.flap.View(w)
	}
	return rainbow(s.flap.Face(w), m.celebrate.frame)
}

func (m Model) viewQueue(w, h int) string {
	f := components.Frame{
		Title:   "submissions",
		Width:   w,
		Height:  h,
		Focused: m.focus == paneQueue,
	}

	if len(m.queue) == 0 {
		return f.Render(" " + theme.Meta.Render("Nothing submitted yet."))
	}

	var b strings.Builder
	rows := 0
	for _, s := range m.queue {
		if rows >= f.InnerHeight() {
			break
		}
		verdictW := maxInt(f.InnerWidth()-18, 8)
		b.WriteString(components.Row([]string{
			cell(theme.Meta.Render(fmt.Sprintf("%04d", s.ProblemID)), 4),
			cell(theme.Meta.Render(truncate(s.Lang, 7)), 7),
			cell(m.verdictCell(s, verdictW), verdictW),
		}))
		b.WriteString("\n")
		rows++

		if badge := m.celebrationBadge(s.Tier); badge != "" && rows < f.InnerHeight() {
			b.WriteString("     " + badge + "\n")
			rows++
		}

		if st := s.stats(); st != "" && rows < f.InnerHeight() {
			b.WriteString("     " + theme.Meta.Render(truncate(st, maxInt(f.InnerWidth()-6, 4))))
			b.WriteString("\n")
			rows++
		}

		if s.Note == "" {
			continue
		}
		for _, line := range wrapPlain(s.Note, f.InnerWidth()-6) {
			if rows >= f.InnerHeight() {
				break
			}
			b.WriteString("     " + theme.Body.Render(line) + "\n")
			rows++
		}
	}
	return f.Render(b.String())
}
