package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) handleSolveMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case editReadyMsg:
		return m.launchEditor(msg.plan)

	case editDoneMsg:
		if msg.err != nil {
			return m, status("Editor exited with an error: "+msg.err.Error(), true)
		}
		m.runResult, m.runSlug = nil, ""

		// record the save first or the next watch tick runs the tests again
		if !m.cfg.RunAfterEdit || !m.noteSolutionChanged() {
			return m, nil
		}
		return m.startRun()

	case runFinishedMsg:
		m.running = false
		if msg.err != nil {
			return m, status(runErrorHint(msg.err), true)
		}
		m.runResult, m.runSlug = &msg.result, msg.slug
		return m, status(runSummary(msg.slug, msg.result), !msg.result.Passed())

	case judgeMsg:
		return m.handleJudgement(msg)
	}

	return m, nil
}
