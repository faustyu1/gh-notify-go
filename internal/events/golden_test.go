package events_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/faustyu/gh-notify-go/internal/events"
	"github.com/faustyu/gh-notify-go/internal/i18n"
)

// -update rewrites the golden files. Review the diff before committing:
// a golden test only protects you if the expected output is read by a human
// at least once.
var update = flag.Bool("update", false, "rewrite golden files")

// Goldens are rendered in the default locale; the ru wording is covered by
// the locale parity tests in internal/i18n.
var goldenLoc = i18n.MustNewBundle().Localizer(i18n.Default)

// assertGolden renders testdata/<name>.json and compares it to
// testdata/<name>.golden.html.
func assertGolden(t *testing.T, kind events.Kind, name string) {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	require.NoError(t, err)

	got, err := events.Render(kind, goldenLoc, json.RawMessage(payload))
	require.NoError(t, err)

	goldenPath := filepath.Join("testdata", name+".golden.html")
	if *update {
		require.NoError(t, os.WriteFile(goldenPath, []byte(got), 0o644))
		return
	}

	want, err := os.ReadFile(goldenPath)
	require.NoError(t, err)
	require.Equal(t, string(want), got)
}

func TestPushGolden(t *testing.T) {
	assertGolden(t, "push", "push")
}

func TestPullRequestOpenedGolden(t *testing.T) {
	assertGolden(t, "pull_request", "pull_request")
}

func TestPullRequestMergedGolden(t *testing.T) {
	assertGolden(t, "pull_request", "pull_request_merged")
}

func TestPullRequestMergedWithoutMergedBy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		sender string
		want   string
	}{
		{"sender available", `{"login":"maintainer"}`, `<a href="https://github.com/maintainer">maintainer</a> merged pull request`},
		{"sender missing", `null`, "Pull request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := json.RawMessage(`{
				"action":"closed",
				"number":128,
				"pull_request":{
					"merged":true,
					"html_url":"https://github.com/acme/app/pull/128",
					"user":{"login":"octocat","html_url":"https://github.com/octocat"}
				},
				"repository":{"full_name":"acme/app","html_url":"https://github.com/acme/app"},
				"sender":` + tc.sender + `
			}`)
			got, err := events.Render("pull_request", goldenLoc, raw)
			require.NoError(t, err)
			require.Contains(t, got, tc.want)
			require.NotContains(t, got, "octocat")
		})
	}
}

func TestIssuesGolden(t *testing.T) {
	assertGolden(t, "issues", "issues")
}

func TestIssueCommentGolden(t *testing.T) {
	assertGolden(t, "issue_comment", "issue_comment")
}

// A comment on a pull request's conversation arrives as issue_comment and
// must still say "pull request".
func TestIssueCommentOnPullRequestGolden(t *testing.T) {
	assertGolden(t, "issue_comment", "issue_comment_pr")
}

func TestPullRequestReviewGolden(t *testing.T) {
	assertGolden(t, "pull_request_review", "pull_request_review")
}

func TestReleaseGolden(t *testing.T) {
	assertGolden(t, "release", "release")
}

func TestForkGolden(t *testing.T) {
	assertGolden(t, "fork", "fork")
}

func TestStarGolden(t *testing.T) {
	assertGolden(t, "star", "star")
}

func TestCreateGolden(t *testing.T) {
	assertGolden(t, "create", "create")
}

func TestDeleteGolden(t *testing.T) {
	assertGolden(t, "delete", "delete")
}

func TestWorkflowRunGolden(t *testing.T) {
	assertGolden(t, "workflow_run", "workflow_run")
}

func TestCommitCommentGolden(t *testing.T) {
	assertGolden(t, "commit_comment", "commit_comment")
}

func TestPRReviewCommentGolden(t *testing.T) {
	assertGolden(t, "pull_request_review_comment", "pull_request_review_comment")
}

func TestGollumGolden(t *testing.T) {
	assertGolden(t, "gollum", "gollum")
}

func TestMemberGolden(t *testing.T) {
	assertGolden(t, "member", "member")
}

func TestPublicGolden(t *testing.T) {
	assertGolden(t, "public", "public")
}

func TestDeploymentGolden(t *testing.T) {
	assertGolden(t, "deployment", "deployment")
}

func TestDeploymentStatusGolden(t *testing.T) {
	assertGolden(t, "deployment_status", "deployment_status")
}

func TestCheckSuiteGolden(t *testing.T) {
	assertGolden(t, "check_suite", "check_suite")
}

func TestDigestGolden(t *testing.T) {
	assertGolden(t, "digest", "digest")
}

func TestPullRequestActionFilter(t *testing.T) {
	require.True(t, events.Wanted("pull_request", "opened"))
	require.True(t, events.Wanted("pull_request", "ready_for_review"))
	// Label churn is the single noisiest PR action; it must not be sent.
	require.False(t, events.Wanted("pull_request", "labeled"))
	require.False(t, events.Wanted("pull_request", "synchronize"))
}

func TestIssuesActionFilter(t *testing.T) {
	require.True(t, events.Wanted("issues", "opened"))
	require.False(t, events.Wanted("issues", "labeled"))
}

func TestGitLabGoldens(t *testing.T) {
	for _, tc := range []struct {
		kind events.Kind
		name string
	}{
		{"gl_push", "gl_push"},
		{"gl_tag_push", "gl_tag_push"},
		{"gl_merge_request", "gl_merge_request"},
		{"gl_merge_request", "gl_merge_request_merged"},
		{"gl_issue", "gl_issue"},
		{"gl_note", "gl_note_mr"},
		{"gl_pipeline", "gl_pipeline"},
		{"gl_release", "gl_release"},
		{"gl_wiki_page", "gl_wiki_page"},
		{"gl_deployment", "gl_deployment"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertGolden(t, tc.kind, tc.name)
		})
	}
}

func TestGiteaGoldens(t *testing.T) {
	for _, tc := range []struct {
		kind events.Kind
		name string
	}{
		{"gt_push", "gt_push"},
		{"gt_create", "gt_create"},
		{"gt_delete", "gt_delete"},
		{"gt_pull_request", "gt_pull_request"},
		{"gt_pull_request_review", "gt_pull_request_review"},
		{"gt_issues", "gt_issues"},
		{"gt_issue_comment", "gt_issue_comment_pr"},
		{"gt_release", "gt_release"},
		{"gt_wiki", "gt_wiki"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertGolden(t, tc.kind, tc.name)
		})
	}
}
