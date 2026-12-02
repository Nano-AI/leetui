package tui

import (
	"github.com/Nano-AI/leetui/internal/auth"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	authFocusBrowsers = iota
	authFocusSession
	authFocusCSRF
	authFocusCount
)

const (
	authFieldSession = iota
	authFieldCSRF
	authFieldCount
)

func authFieldForFocus(focus int) (int, bool) {
	switch focus {
	case authFocusSession:
		return authFieldSession, true
	case authFocusCSRF:
		return authFieldCSRF, true
	}
	return 0, false
}

func (m Model) beginAuth() (Model, tea.Cmd) {
	m.openOverlay(modeAuth)
	m.authErr = ""
	m.importing = ""
	m.authReveal = false
	m.authVerify = false
	m.browsers = auth.DetectBrowsers()
	m.browserIdx = 0

	for i := range m.authFields {
		m.authFields[i].SetValue("")
		m.authFields[i].EchoMode = textinput.EchoPassword
		m.authFields[i].Blur()
	}

	m.authFocus = authFocusSession
	if len(m.browsers) > 0 {
		m.authFocus = authFocusBrowsers
	}
	return m.applyAuthFocus(), textinput.Blink
}

func (m Model) applyAuthFocus() Model {
	for i := range m.authFields {
		m.authFields[i].Blur()
	}
	if f, ok := authFieldForFocus(m.authFocus); ok {
		m.authFields[f].Focus()
	}
	return m
}

func (m Model) authFocusStart() int {
	if len(m.browsers) == 0 {
		return authFocusSession
	}
	return authFocusBrowsers
}

func (m Model) moveAuthFocus(delta int) Model {
	start := m.authFocusStart()
	span := authFocusCount - start
	next := ((m.authFocus-start+delta)%span + span) % span
	m.authFocus = start + next
	return m.applyAuthFocus()
}

func (m Model) closeAuth() Model {
	m.closeOverlay()
	m.authErr = ""
	m.authVerify = false
	m.authReveal = false
	m.importing = ""
	m.importedFrom = ""
	for i := range m.authFields {
		m.authFields[i].Blur()
		m.authFields[i].SetValue("")
	}
	return m
}

func (m Model) authCreds() auth.Credentials {
	return auth.Credentials{
		Session: auth.Clean(m.authFields[authFieldSession].Value()),
		CSRF:    auth.Clean(m.authFields[authFieldCSRF].Value()),
	}
}

func (m Model) handleAuthKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.authVerify {
		if key == "esc" || key == "ctrl+c" {
			return m.closeAuth(), nil
		}
		return m, nil
	}

	switch key {
	case "esc", "ctrl+c":
		return m.closeAuth(), nil

	case "tab", "shift+tab", "up", "down":
		if m.authFocus == authFocusBrowsers && (key == "up" || key == "down") {
			return m.moveBrowserCursor(key), nil
		}
		if key == "shift+tab" || key == "up" {
			return m.moveAuthFocus(-1), nil
		}
		return m.moveAuthFocus(1), nil

	case "ctrl+r":
		m.authReveal = !m.authReveal
		echo := textinput.EchoPassword
		if m.authReveal {
			echo = textinput.EchoNormal
		}
		for i := range m.authFields {
			m.authFields[i].EchoMode = echo
		}
		return m, nil

	case "enter":
		if m.authFocus == authFocusBrowsers {
			if m.browserIdx < len(m.browsers) {
				return m.importFromBrowser(m.browsers[m.browserIdx])
			}
			return m, nil
		}
		return m.submitAuth()
	}

	if m.authFocus == authFocusBrowsers && len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
		if n := int(key[0] - '1'); n < len(m.browsers) {
			return m.importFromBrowser(m.browsers[n])
		}
		return m, nil
	}

	field, ok := authFieldForFocus(m.authFocus)
	if !ok {
		return m, nil
	}

	var cmd tea.Cmd
	m.authFields[field], cmd = m.authFields[field].Update(msg)

	if creds, ok := auth.Sniff(m.authFields[field].Value()); ok {
		m.authFields[authFieldSession].SetValue(creds.Session)
		m.authFields[authFieldCSRF].SetValue(creds.CSRF)
		m.authErr = ""
		m.authFocus = authFocusCSRF
		m = m.applyAuthFocus()
		m.authFields[authFieldCSRF].CursorEnd()
	}

	return m, cmd
}

func (m Model) moveBrowserCursor(key string) Model {
	if len(m.browsers) == 0 {
		return m
	}
	limit := minInt(len(m.browsers), authMaxBrowsers)
	if key == "up" {
		if m.browserIdx == 0 {
			m.authFocus = authFocusCSRF
			return m.applyAuthFocus()
		}
		m.browserIdx--
		return m
	}
	if m.browserIdx+1 >= limit {
		m.authFocus = authFocusSession
		return m.applyAuthFocus()
	}
	m.browserIdx++
	return m
}

func (m Model) submitAuth() (tea.Model, tea.Cmd) {
	creds := m.authCreds()

	if creds.Session == "" {
		m.authFocus = authFocusSession
		return m.applyAuthFocus(), nil
	}
	if creds.CSRF == "" {
		m.authFocus = authFocusCSRF
		return m.applyAuthFocus(), nil
	}

	m.authFields[authFieldSession].SetValue(creds.Session)
	m.authFields[authFieldCSRF].SetValue(creds.CSRF)

	m.authErr = ""
	m.authVerify = true
	return m, m.verifyCredentials(creds, authSourcePaste)
}
