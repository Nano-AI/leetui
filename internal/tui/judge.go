package tui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Nano-AI/leetui/internal/leetcode"
	"github.com/Nano-AI/leetui/internal/runner"
	"github.com/Nano-AI/leetui/internal/tui/theme"
)

func (m Model) handleJudgement(msg judgeMsg) (tea.Model, tea.Cmd) {
	for i := range m.queue {
		if m.queue[i].flap.ID != msg.flapID {
			continue
		}
		if msg.err != nil && msg.submitted {
			cmd := m.queue[i].flap.FlipTo("verdict unknown", theme.Amber)
			return m, tea.Batch(cmd, status(verdictUnreadHint(msg.err), true))
		}
		if msg.err != nil {
			flapText, color := "failed", theme.WA
			if errors.Is(msg.err, leetcode.ErrSessionExpired) {
				flapText, color = "session expired", theme.Amber
				m.queue[i].Note = sessionExpiredNote
			}
			cmd := m.queue[i].flap.FlipTo(flapText, color)
			return m, tea.Batch(cmd, status(judgeErrorHint(msg.err), true))
		}

		j := msg.judgement
		v := verdictOf(j)
		m.queue[i].Verdict = v
		m.queue[i].Runtime = j.Runtime
		m.queue[i].Memory = j.Memory
		m.queue[i].Percentile = j.RuntimePercentile
		m.queue[i].MemoryPct = j.MemoryPercentile
		m.queue[i].Correct, m.queue[i].Total = j.TotalCorrect, j.TotalTestcases

		cmds := []tea.Cmd{
			m.queue[i].flap.FlipTo(v.Text(), v.Color()),
			m.recordVerdict(msg.detail.Slug, j),
			status(judgeSummary(j), !j.Accepted()),
		}
		if j.Accepted() {
			cmds = append(cmds, m.commitAccepted(msg.detail, msg.lang, j))
			m.queue[i].Tier = tierFor(j.RuntimePercentile, j.MemoryPercentile)
			cmds = append(cmds, m.beginCelebration(m.queue[i].flap.ID, m.queue[i].Tier))
		}
		return m, tea.Batch(cmds...)
	}
	return m, nil
}

func runSummary(slug string, r runner.Result) string {
	passed, failed, errored := r.Summary()

	switch {
	case r.CompileErr != "":
		return "Did not compile. Press s to see the judge's message."
	case errored > 0:
		return fmt.Sprintf("%d of %d cases crashed.", errored, len(r.Cases))
	case failed == 0 && passed > 0:
		return fmt.Sprintf("All %d cases passed. Press s to submit.", passed)
	case failed > 0 && !runner.HasOverride(slug):
		return fmt.Sprintf("%d of %d cases mismatched - this problem has no curated "+
			"comparator, so press s to check on the judge.", failed, passed+failed)
	case failed > 0:
		return fmt.Sprintf("%d of %d cases failed.", failed, passed+failed)
	default:
		return fmt.Sprintf("Ran %d cases; none had an expected answer to check against.", len(r.Cases))
	}
}

func runErrorHint(err error) string {
	switch {
	case errors.Is(err, runner.ErrNoToolchain):
		return err.Error()
	case errors.Is(err, runner.ErrLangNotLocal):
		return err.Error() + ". Press s to run it on the judge."
	default:
		return "Could not run: " + err.Error()
	}
}

func (m *Model) recordVerdict(slug string, j leetcode.Judgement) tea.Cmd {
	st := leetcode.StatusAttempted
	if j.Accepted() {
		st = leetcode.StatusAccepted
	}
	store := m.store
	reload := m.loadRows()

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = store.SetStatus(ctx, slug, st)
		return reload()
	}
}
