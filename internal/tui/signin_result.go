package tui

import (
	"context"
	"errors"
	"strings"

	"github.com/Nano-AI/leetui/internal/auth"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) handleAuthVerified(msg authVerifiedMsg) (tea.Model, tea.Cmd) {
	// panel closed while this was in flight means the user cancelled
	if m.mode != modeAuth {
		return m, nil
	}

	m.authVerify = false
	from := m.importedFrom
	m.importedFrom = ""

	if msg.err != nil {
		m.authErr = verifyFailureHint(msg.err)
		return m, nil
	}

	if !msg.status.IsSignedIn {
		if msg.source == authSourceImport {
			m.authErr = "The session in " + from + " has expired. Sign in there again, or enter cookies below."
		} else {
			m.authErr = "LeetCode rejected these cookies. They may have expired - copy them again."
		}
		return m, nil
	}

	creds := msg.creds
	creds.Username = msg.status.Username

	backend, err := auth.Store(creds)
	if err != nil {
		m.authErr = storeFailureHint(err)
		return m, nil
	}

	m.client.SetCredentials(creds)
	m.username, m.premium = msg.status.Username, msg.status.IsPremium
	m.dropNotes()

	return m.closeAuth(), tea.Batch(
		m.loadAccount(),
		status(signedInMessage(creds.Username, from, backend), false),
	)
}

func signedInMessage(username, from string, b auth.Backend) string {
	var sb strings.Builder
	sb.WriteString("Signed in")
	if username != "" {
		sb.WriteString(" as " + username)
	}
	if from != "" {
		sb.WriteString(" from " + from)
	}

	if b.Secure() {
		sb.WriteString(". Press S to sync.")
		return sb.String()
	}
	sb.WriteString(", saved to " + b.Describe() + " (no keychain here). Press S to sync.")
	return sb.String()
}

func verifyFailureHint(err error) string {
	if errors.Is(err, auth.ErrSessionExpired) {
		return "LeetCode rejected these cookies. They may have expired - copy them again."
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "Timed out reaching LeetCode. The cookies were not saved; press enter to retry."
	}
	return "Could not reach LeetCode to check these: " + err.Error()
}

func storeFailureHint(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "readable by others"):
		return msg
	case strings.Contains(msg, "credential helper"):
		return msg + " - fix it, or clear [auth] helper in config.toml to use a file."
	default:
		return "Verified, but could not save: " + msg
	}
}
