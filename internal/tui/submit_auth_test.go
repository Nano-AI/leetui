package tui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Nano-AI/leetui/internal/auth"
	"github.com/Nano-AI/leetui/internal/leetcode"
	"github.com/Nano-AI/leetui/internal/syncer"
	"github.com/Nano-AI/leetui/internal/tui/components"
	"github.com/Nano-AI/leetui/internal/tui/theme"
)

type fakeLeetCode struct {
	submitStatus int

	mu       sync.Mutex
	requests []string
}

func (f *fakeLeetCode) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.mu.Unlock()

	status, body := http.StatusOK, ""
	switch r.URL.Path {
	case "/graphql/":
		signedIn := strings.Contains(r.Header.Get("Cookie"), testSession)
		body = fmt.Sprintf(`{"data":{"userStatus":{"isSignedIn":%v,"username":"ada"}}}`, signedIn)
	case "/problems/two-sum/submit/":
		status, body = f.submitStatus, `{"submission_id":7}`
	case "/submissions/detail/7/check/":
		body = `{"state":"SUCCESS","status_code":10,"status_msg":"Accepted","status_runtime":"3 ms","runtime_percentile":91.5}`
	default:
		return nil, io.ErrUnexpectedEOF
	}
	return &http.Response{StatusCode: status, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func (f *fakeLeetCode) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.requests...)
}

func bootOnTwoSum(t *testing.T, fake *fakeLeetCode, creds auth.Credentials) Model {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	components.ReduceMotion = true
	t.Cleanup(func() { components.ReduceMotion = false })

	m := boot(t, true, 140, 40)
	m.cfg.Workspace = t.TempDir()
	m.cfg.DefaultLang = "python3"
	prepared(t, m, m.cfg.Workspace)

	m.client = leetcode.New(leetcode.WithHTTPClient(&http.Client{Transport: fake}),
		leetcode.WithCredentials(creds), leetcode.WithRateLimit(1000))
	m.sync = syncer.New(m.client, m.store, 100)

	m = driveAwaiting[detailMsg](t, m, key("enter"))
	if m.mode != modeSolve || m.detail == nil || m.detail.Slug != "two-sum" {
		t.Fatalf("did not open two-sum: mode %v", m.mode)
	}
	return m
}

func TestSignedOutSubmitExplainsAndRecoversAfterSignIn(t *testing.T) {
	fake := &fakeLeetCode{submitStatus: http.StatusOK}
	m := bootOnTwoSum(t, fake, auth.Credentials{})

	m = drive(t, m, key("s"), key("s"))

	if len(m.queue) != 1 {
		t.Fatalf("pressing s twice signed out left %d rows, want 1", len(m.queue))
	}
	if m.queue[0].Verdict.Resolved() {
		t.Errorf("a submission that was never sent has verdict %v", m.queue[0].Verdict)
	}
	view := stripANSI(m.View())
	for _, want := range []string{theme.Display("signed out"), "Nothing was sent.", signedOutStatus} {
		if !strings.Contains(view, want) {
			t.Errorf("view does not show %q:\n%s", want, view)
		}
	}
	if got := fake.sent(); len(got) != 0 {
		t.Fatalf("signed out submit reached the network: %v", got)
	}

	m = drive(t, m, key("a"))
	if m.mode != modeAuth || m.authFocus != authFocusSession {
		t.Fatalf("a did not open sign-in on the session field: mode %v focus %d", m.mode, m.authFocus)
	}
	m = paste(t, m, testSession)
	m = drive(t, m, key("tab"))
	m = paste(t, m, testCSRF)
	m = driveAwaiting[authVerifiedMsg](t, m, key("enter"))

	if m.mode != modeSolve {
		t.Fatalf("signing in from the problem left mode %v, want the problem view", m.mode)
	}
	if !m.client.Authenticated() {
		t.Fatal("verified cookies were not attached to the client")
	}
	if len(m.queue) != 0 {
		t.Errorf("the signed out row outlived signing in: %+v", m.queue)
	}

	m = driveAwaiting[judgeMsg](t, m, key("s"))

	if len(m.queue) != 1 || m.queue[0].Verdict != theme.Accepted {
		t.Fatalf("queue after signing in and submitting = %+v, want one accepted row", m.queue)
	}
	view = stripANSI(m.View())
	if !strings.Contains(view, theme.Display("accepted")) {
		t.Errorf("view does not show the accepted verdict:\n%s", view)
	}
	if strings.Contains(view, theme.Display("signed out")) {
		t.Errorf("the signed out row outlived signing in:\n%s", view)
	}
}

func TestExpiredSessionSubmitSaysToSignInAgain(t *testing.T) {
	fake := &fakeLeetCode{submitStatus: http.StatusForbidden}
	m := bootOnTwoSum(t, fake, auth.Credentials{Session: testSession, CSRF: testCSRF})

	m = driveAwaiting[judgeMsg](t, m, key("s"))

	if len(m.queue) != 1 {
		t.Fatalf("queue has %d rows, want 1", len(m.queue))
	}
	if got := m.queue[0].Verdict; got == theme.RuntimeError || got.Resolved() {
		t.Errorf("an unjudged submission claims verdict %v", got)
	}
	if m.queue[0].Note != sessionExpiredNote {
		t.Errorf("row note = %q, want the expired session note", m.queue[0].Note)
	}
	view := stripANSI(m.View())
	for _, want := range []string{theme.Display("session expired"), "session expired, so the", sessionExpiredStatus} {
		if !strings.Contains(view, want) {
			t.Errorf("view does not show %q:\n%s", want, view)
		}
	}
}

func TestVerdictIsRecordedOnTheSubmittedProblem(t *testing.T) {
	fake := &fakeLeetCode{submitStatus: http.StatusOK}
	m := bootOnTwoSum(t, fake, auth.Credentials{Session: testSession, CSRF: testCSRF})
	ctx := context.Background()

	twoSum := seedProblems()[0]
	twoSum.Status = leetcode.StatusNone
	if err := m.store.UpsertSummaries(ctx, []leetcode.ProblemSummary{twoSum}); err != nil {
		t.Fatal(err)
	}
	m = drive(t, m, m.queryRows()())
	if err := m.store.SetDetail(ctx, &leetcode.Problem{
		QuestionID: "42", FrontendID: "42", Title: "Trapping Rain Water", Slug: "trapping-rain-water",
		Content: "<p>Compute how much water it can trap.</p>",
	}); err != nil {
		t.Fatal(err)
	}

	next, submit := m.Update(key("s"))
	m = next.(Model)
	var judged tea.Msg
	for _, msg := range gather([]tea.Cmd{submit}, awaitBudget, isMsg[judgeMsg]) {
		if _, ok := msg.(judgeMsg); ok {
			judged = msg
		}
	}
	if judged == nil {
		t.Fatal("submitting two-sum produced no verdict")
	}

	m = drive(t, m, key("esc"), key("down"))
	if m.detail == nil || m.detail.Slug != "trapping-rain-water" {
		t.Fatalf("cursor did not move on to trapping-rain-water: detail %+v", m.detail)
	}
	m = drive(t, m, judged)

	for slug, want := range map[string]leetcode.Status{
		"two-sum":             leetcode.StatusAccepted,
		"trapping-rain-water": leetcode.StatusNone,
	} {
		d, err := m.store.Get(ctx, slug)
		if err != nil {
			t.Fatal(err)
		}
		if leetcode.Status(d.Status) != want {
			t.Errorf("%s status = %q, want %q", slug, d.Status, want)
		}
	}
	if row := m.rows[0]; row.Slug != "two-sum" || leetcode.Status(row.Status) != leetcode.StatusAccepted {
		t.Errorf("board row %s still shows status %q after the verdict", row.Slug, row.Status)
	}
}
