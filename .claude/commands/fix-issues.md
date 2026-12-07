---
description: Pick 5 GitHub issues, fix each with a go-dev-junior agent in its own worktree, review, and open a PR per fix. Issues that need substantial design are labeled "hard" and skipped.
---

Fix five open GitHub issues of this repo in parallel, one `go-dev-junior` agent
per issue, and open one pull request per fix. You are the reviewer: nothing is
pushed until you have read the diff and are satisfied with it.

An issue whose fix needs substantial design is not for this command. Label it
`hard` and skip it, so that a later run does not pick it again. "Substantial
design" means the fix is not a matter of making the code do what the issue
already says it should: the correct behavior is still undecided, it needs a new
language or VM semantic, a new public API, or a change that cuts across several
subsystems. A fix that is merely long or tedious is not hard.

## 1. Pick

1. `git fetch origin`, and make sure the `hard` label exists:
   `gh label create hard --description "Needs substantial design" --color B60205 2>/dev/null || true`
2. List the candidates: open issues without the `hard` label and without a
   linked pull request
   (`gh issue list --state open --search "-label:hard -linked:pr" --limit 50`).
3. Pick 5. Read each one in full (`gh issue view <n> --comments`) and enough of
   the code it names to judge the size of the fix. Prefer issues with a clear
   reproduction, and issues that touch different files, so the five PRs do not
   conflict with each other.
4. If a picked issue needs substantial design, label it
   (`gh issue edit <n> --add-label hard`) and skip it. Do not pick a replacement:
   a run handles the 5 it picked, and fewer than 5 PRs is a normal outcome.

## 2. Assign

Start one `go-dev-junior` agent per remaining issue, all in a single message so
they run in parallel, each with `isolation: "worktree"`. The agent knows only
what the brief says, so give it:

- The issue number, title, and full text, and what you learned reading the code:
  the files involved and the fix you expect.
- The branch to work on: `git switch -c fix/issue-<n> origin/main` in its
  worktree, before any change.
- What done looks like: a regression test that fails without the fix and passes
  with it, the fix itself and nothing unrelated, generated files and golden
  files updated as `CLAUDE.md` describes, `make test` passing, and the work
  committed on the branch. It does not push. If a test that has nothing to do
  with the change fails, it runs that test alone before blaming the change:
  some tests are flaky when five agents run the suite at once.
- The abort rule: if it finds during the work that the fix needs substantial
  design (as defined above; repeat the definition in the brief), it stops,
  discards its changes, and makes no commit. Its report then starts with
  `HARD:` followed by what it found. It does not push through with a partial or
  speculative fix.
- What to report: the branch, the worktree path, the root cause, what it
  changed, and the result of `make test`.

## 3. Review and push

Handle each agent as it finishes.

- **Report starts with `HARD:`**: label the issue `hard`, delete the branch if
  it was created, and skip it.
- **Otherwise review the fix**: read `git diff origin/main...fix/issue-<n>` in
  full. Check that it fixes the root cause the issue describes and not just the
  symptom, that the regression test would have caught the bug, that nothing
  unrelated changed, and that it follows the conventions of `CLAUDE.md`. If the
  report leaves the test result in doubt, run the relevant tests in the agent's
  worktree yourself.
  - Problems you can state precisely: send them back to the same agent with
    SendMessage, and review again when it reports.
  - The diff shows that the fix needs substantial design after all: label the
    issue `hard`, delete the branch, and skip it.
- **When the fix passes review**: `git push -u origin fix/issue-<n>`, then open
  the pull request against `main` with `gh pr create`. The title says what was
  fixed; the body gives the root cause, the fix, how it was tested, and
  `Fixes #<n>`. Then remove the agent's worktree (`git worktree remove <path>`);
  the branch stays.

## 4. Report

End with a table of the 5 issues: for each, the PR URL, or `hard` and the reason
in one sentence. Mention anything left behind (a worktree, an unpushed branch)
and why.
