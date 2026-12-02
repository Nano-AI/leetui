package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Nano-AI/leetui/internal/auth"
	"github.com/Nano-AI/leetui/internal/leetcode"
)

type fakeJudge struct {
	submitStatus, checkStatus int
	requests                  int
}

func (f *fakeJudge) RoundTrip(r *http.Request) (*http.Response, error) {
	f.requests++
	status := f.submitStatus
	if strings.HasSuffix(r.URL.Path, "/check/") {
		status = f.checkStatus
	}
	return &http.Response{StatusCode: status, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(`{"submission_id":7}`)), Request: r}, nil
}

func TestSubmitTellsYouToSignIn(t *testing.T) {
	signedIn := auth.Credentials{Session: "stale", CSRF: "stale"}
	cases := []struct {
		name  string
		creds auth.Credentials
		judge fakeJudge
		want  string
	}{
		{"signed out", auth.Credentials{}, fakeJudge{},
			`not submitted: you are signed out. LeetCode only judges answers from a signed-in account. Run "leetui login", then submit again.`},
		{"expired", signedIn, fakeJudge{submitStatus: http.StatusForbidden},
			`not submitted: your LeetCode session expired. Run "leetui login", then submit again.`},
		{"verdict unread", signedIn, fakeJudge{submitStatus: http.StatusOK, checkStatus: http.StatusForbidden},
			`submitted, but the verdict could not be read: leetcode session expired; check leetcode.com before submitting again`},
	}
	for _, contest := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("contest=%v/%s", contest, tc.name), func(t *testing.T) {
				a, path := selectedFixture(t, "solution.py")
				judge := tc.judge
				a.client = leetcode.New(leetcode.WithHTTPClient(&http.Client{Transport: &judge}),
					leetcode.WithCredentials(tc.creds), leetcode.WithRateLimit(1000))

				var code int
				var err error
				if contest {
					if err := a.store.SetContest(context.Background(), &leetcode.Contest{
						ContestBrief: leetcode.ContestBrief{Slug: "weekly-test"},
						Questions:    []leetcode.ContestQuestion{{Slug: "selected-answer", QuestionID: "101"}},
					}); err != nil {
						t.Fatal(err)
					}
					code, err = contestSubmit(a, "weekly-test", path, "")
				} else {
					code, err = runSubmit(a, []string{path})
				}

				if code != exitProblem || err == nil || err.Error() != tc.want {
					t.Fatalf("got %d, %v\nwant %d, %s", code, err, exitProblem, tc.want)
				}
				if !tc.creds.Valid() && judge.requests != 0 {
					t.Errorf("signed out submit sent %d requests", judge.requests)
				}
			})
		}
	}
}
