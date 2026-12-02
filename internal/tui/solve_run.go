package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Nano-AI/leetui/internal/leetcode"
	"github.com/Nano-AI/leetui/internal/runner"
	"github.com/Nano-AI/leetui/internal/store"
	"github.com/Nano-AI/leetui/internal/tui/theme"
	"github.com/Nano-AI/leetui/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) runLocalCmd(d *store.Detail, lang runner.Lang) tea.Cmd {
	engine := m.engine
	model := m

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()

		dir, _, err := model.prepare(ctx, d, lang)
		if err != nil {
			return runFinishedMsg{err: err}
		}

		p := runner.Problem{Slug: d.Slug, Title: d.Title, MetaData: d.MetaData}
		if err := engine.Generate(ctx, p, lang, dir); err != nil {
			return runFinishedMsg{err: err}
		}

		ws, err := workspace.New(model.cfg.Workspace)
		if err != nil {
			return runFinishedMsg{err: err}
		}
		raw, err := ws.ReadFile(d.NumericID, d.Slug, workspace.TestcasesFile)
		if err != nil {
			return runFinishedMsg{err: fmt.Errorf("read test cases: %w", err)}
		}
		cases := runner.LoadCases(raw)
		if len(cases) == 0 {
			return runFinishedMsg{err: fmt.Errorf("no test cases in %s", workspace.TestcasesFile)}
		}

		res, err := engine.Run(ctx, dir, lang, cases, runner.RuleFor(d.Slug))
		return runFinishedMsg{slug: d.Slug, result: res, err: err}
	}
}

func (m Model) submitCmd(d *store.Detail, lang runner.Lang, flapID int) tea.Cmd {
	client := m.client
	model := m

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()

		notSent := func(err error) judgeMsg {
			return judgeMsg{flapID: flapID, detail: d, lang: lang, err: err}
		}

		_, file, err := model.prepare(ctx, d, lang)
		if err != nil {
			return notSent(err)
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return notSent(fmt.Errorf("read solution: %w", err))
		}
		// LeetCode rejects the scaffolding around the marked region as duplicate
		code := runner.ExtractCode(lang, string(raw))
		if strings.TrimSpace(code) == "" {
			return notSent(fmt.Errorf("nothing to submit: %s is empty between its markers", lang.Filename()))
		}

		// judge wants internal questionId not frontend id
		if d.QuestionID == "" {
			return notSent(fmt.Errorf("%s has no questionId cached; reopen it first", d.Slug))
		}

		id, err := client.Submit(ctx, leetcode.Submission{
			Slug: d.Slug, QuestionID: d.QuestionID, Lang: lang.Slug, Code: code,
		})
		if err != nil {
			return notSent(err)
		}

		j, err := client.Poll(ctx, id, nil)
		return judgeMsg{flapID: flapID, detail: d, lang: lang, judgement: j, err: err, submitted: true}
	}
}

func verdictOf(j leetcode.Judgement) theme.Verdict {
	switch j.StatusCode {
	case leetcode.VerdictAccepted:
		return theme.Accepted
	case leetcode.VerdictWrongAnswer:
		return theme.WrongAnswer
	case leetcode.VerdictTimeLimitExceeded:
		return theme.TimeLimitExceeded
	case leetcode.VerdictMemoryLimitExceeded:
		return theme.MemoryLimitExceeded
	case leetcode.VerdictCompileError:
		return theme.CompileError
	case leetcode.VerdictRuntimeError:
		return theme.RuntimeError
	default:
		return theme.Judging
	}
}
