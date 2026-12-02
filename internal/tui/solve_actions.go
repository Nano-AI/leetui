package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Nano-AI/leetui/internal/editor"
	"github.com/Nano-AI/leetui/internal/runner"
	"github.com/Nano-AI/leetui/internal/store"
	"github.com/Nano-AI/leetui/internal/tui/components"
	"github.com/Nano-AI/leetui/internal/tui/theme"
)

// ready returns the selected problem, or a command explaining why it is not usable yet.
//
// Every solve action needs the same three things — a selected row, a cached statement,
// and a language the problem offers — so the check lives in one place and each action
// stays about its own job.
func (m Model) ready() (*store.Detail, runner.Lang, tea.Cmd) {
	if m.detail == nil || m.cursor >= len(m.rows) || m.detail.Slug != m.rows[m.cursor].Slug {
		return nil, m.lang, status("Still loading this problem.", false)
	}
	if len(m.detail.Snippets) == 0 {
		return nil, m.lang, status("No starter code cached yet. Give it a moment.", false)
	}
	if _, ok := m.detail.Snippets[m.lang.Slug]; !ok {
		return nil, m.lang, status(
			fmt.Sprintf("%s does not offer %s. Press l to pick another language.",
				m.detail.Title, m.lang.Display), true)
	}
	return m.detail, m.lang, nil
}

// startEdit lays out the problem folder and opens the solution in the editor.
//
// With no editor chosen yet, this opens the picker instead of guessing. Guessing is how
// someone ends up in vi without knowing how to leave.
func (m Model) startEdit() (tea.Model, tea.Cmd) {
	d, lang, bail := m.ready()
	if bail != nil {
		return m, bail
	}
	if m.cfg.Editor == "" {
		return m.openEditorPicker()
	}
	m.enterProblem()
	return m, m.editCmd(d, lang)
}

// openEditorPicker lists the editors installed on this machine.
func (m Model) openEditorPicker() (tea.Model, tea.Cmd) {
	m.editors = editor.Detect()
	if len(m.editors) == 0 {
		return m, status("No editor found. Set one in "+m.cfg.Path()+".", true)
	}
	m.picking, m.pickIdx = pickEditor, 0
	return m, nil
}

// startRun executes the solution locally.
//
// Languages with no local driver are routed to the judge rather than refused — that is
// a routing decision, not a failure (D-004).
func (m Model) startRun() (tea.Model, tea.Cmd) {
	d, lang, bail := m.ready()
	if bail != nil {
		return m, bail
	}
	if m.running {
		return m, status("Already running.", false)
	}
	// And running claims it back.
	m.queueOnTop = false

	if !m.engine.Supports(lang) {
		hint := fmt.Sprintf("%s has no local runner. Press s to submit instead.", lang.Display)
		if local, ok := m.engine.(*runner.Local); ok {
			if bin := local.MissingToolchain(lang); bin != "" {
				hint = fmt.Sprintf("%s needs %s on your PATH. Install it, or press s to submit.",
					lang.Display, bin)
			}
		}
		return m, status(hint, true)
	}

	m.enterProblem()
	m.running = true
	return m, tea.Batch(m.runLocalCmd(d, lang), status("Running "+lang.Display+"…", false))
}

// startSubmit sends the solution to the judge and puts a flap in the queue.
func (m Model) startSubmit() (tea.Model, tea.Cmd) {
	d, lang, bail := m.ready()
	if bail != nil {
		return m, bail
	}
	if !m.client.Authenticated() {
		m.pushQueue(d, lang, "signed out", signedOutNote)
		return m, status(signedOutStatus, true)
	}

	flapID := m.pushQueue(d, lang, theme.Pending.Text(), "")
	return m, tea.Batch(
		m.submitCmd(d, lang, flapID),
		status("Submitted "+d.Title+" as "+lang.Display+"…", false),
	)
}

func (m *Model) pushQueue(d *store.Detail, lang runner.Lang, flapText, note string) int {
	m.enterProblem()
	m.queueOnTop = true

	flap := components.NewFlap(m.nextFlapID, theme.Display(flapText), theme.Amber)
	m.nextFlapID++

	m.dropNotes()
	m.queue = append([]queueItem{{ProblemID: d.NumericID, Lang: lang.Slug, Note: note, flap: flap}}, m.queue...)
	if len(m.queue) > 8 {
		m.queue = m.queue[:8]
	}
	return flap.ID
}

func (m *Model) dropNotes() {
	var kept []queueItem
	for _, q := range m.queue {
		if q.Note == "" {
			kept = append(kept, q)
		}
	}
	m.queue = kept
}
