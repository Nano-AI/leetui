package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Nano-AI/leetui/internal/leetcode"
	"github.com/Nano-AI/leetui/internal/runner"
	"github.com/Nano-AI/leetui/internal/solve"
	"github.com/Nano-AI/leetui/internal/store"
	"github.com/Nano-AI/leetui/internal/vcs"
)

func runSubmit(a *app, args []string) (int, error) {
	fs, lang := flags("submit")
	rest, err := parseFlags(fs, args)
	if err != nil {
		return exitProblem, err
	}
	if len(rest) > 1 {
		return exitProblem, fmt.Errorf("usage: leetui submit [problem|file] [--lang language]")
	}
	arg := first(rest)

	if !a.client.Authenticated() {
		return exitProblem, errSignedOut
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	d, err := a.problem(ctx, arg)
	if err != nil {
		return exitProblem, notSubmitted(err)
	}
	l, err := a.language(*lang, arg)
	if err != nil {
		return exitProblem, err
	}

	out, err := solve.Select(a.cfg.Workspace, arg, d, l)
	if err != nil {
		return exitProblem, err
	}

	raw, err := os.ReadFile(out.Solution)
	if err != nil {
		return exitProblem, fmt.Errorf("read solution: %w", err)
	}
	// LeetCode rejects the scaffolding around the marked region as duplicate
	code := runner.ExtractCode(l, string(raw))
	if strings.TrimSpace(code) == "" {
		return exitProblem, fmt.Errorf("nothing to submit: %s is empty between its markers", out.Solution)
	}

	// judge wants internal questionId not frontend id
	if d.QuestionID == "" {
		return exitProblem, fmt.Errorf("%s has no questionId cached; run `leetui pull %s` first",
			d.Slug, d.Slug)
	}

	fmt.Fprintf(os.Stderr, "submitting %d. %s as %s…\n", d.NumericID, d.Title, l.Display)

	id, err := a.client.Submit(ctx, leetcode.Submission{
		Slug: d.Slug, QuestionID: d.QuestionID, Lang: l.Slug, Code: code,
	})
	if err != nil {
		return exitProblem, notSubmitted(err)
	}

	j, err := a.client.Poll(ctx, id, nil)
	if err != nil {
		return exitProblem, verdictUnread(err)
	}
	exit := reportJudgement(os.Stdout, j)

	if j.Accepted() {
		commitAccepted(a, d, l, j, out)
	}
	return exit, nil
}

var errSignedOut = errors.New("not submitted: you are signed out. " +
	`LeetCode only judges answers from a signed-in account. Run "leetui login", then submit again.`)

func notSubmitted(err error) error {
	if errors.Is(err, leetcode.ErrSessionExpired) {
		return errors.New(`not submitted: your LeetCode session expired. Run "leetui login", then submit again.`)
	}
	return err
}

func verdictUnread(err error) error {
	return fmt.Errorf("submitted, but the verdict could not be read: %w; check leetcode.com before submitting again", err)
}

func commitAccepted(a *app, d *store.Detail, l runner.Lang, j leetcode.Judgement, out solve.Layout) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	filename, err := filepath.Rel(out.Dir, out.Solution)
	if err != nil {
		fmt.Fprintf(os.Stderr, "not committed: %v\n", err)
		return
	}
	res, err := solve.Commit(ctx, filepath.Dir(out.Dir), a.cfg.Git, solve.Solved{
		ID: d.NumericID, Slug: d.Slug, Title: d.Title,
		Lang: l.Display, Filename: filename, Dir: out.Dir,
		Runtime: j.Runtime, Percentile: j.RuntimePercentile,
	})
	routine := errors.Is(err, vcs.ErrNotRepo) || errors.Is(err, vcs.ErrNoGit) ||
		errors.Is(err, vcs.ErrNothingToCommit)
	switch {
	case err == nil:
		fmt.Fprintf(os.Stderr, "committed %s as %s\n", plural(res.Files, "file"), res.Short)
	case !routine:
		fmt.Fprintf(os.Stderr, "not committed: %v\n", err)
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
