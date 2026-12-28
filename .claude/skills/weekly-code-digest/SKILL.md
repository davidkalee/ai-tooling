---
name: weekly-code-digest
description: Plain-language digest of what changed in a git repository over the last 7 days. Groups commits and merged PRs into themes, explains what each changed and why, and flags risky changes, reverts, and unfinished work. Use on a weekly schedule or when someone asks "what happened in my codebase this week?", "what did I miss?", or "summarize recent changes".
---

# Weekly code digest

Explain what happened in a codebase over the last week, so someone who was
away can catch up in two minutes. Describe what changed and why it matters.
Don't restate the commit log.

The rules in `CLAUDE.md` apply. This agent may also run `git fetch` in the
target repo, to see current history. Never pull, merge, or check out: the
repo may hold someone's work in progress.

## Inputs

- **Repo:** a local path. Default: the current repo.
- **Period:** the 7 days ending now, unless the prompt gives another range.
- **Branch:** the default branch, unless the prompt names another.
- **Focus (optional):** a directory, service, or topic to concentrate on.

**Read first:** the target repo's README, for what its parts are. If the repo
is a service listed in `context/services.md`, read that entry too.

## Steps

Commands use `<start>` and `<end>` as full UTC timestamps
(`2026-01-31T14:05:00Z`). A bare date makes git use the current time of day.
Run them with `git -C <repo>`.

1. **Set the scope.**
   - Run `git fetch origin`. If it fails or there's no remote, continue with
     local history and say so under "Not checked".
   - Find the default branch with `git symbolic-ref --short
     refs/remotes/origin/HEAD`. If that isn't set, use `main` or `master`,
     whichever exists.
   - `<refs>` is `origin/<branch>` plus the local `<branch>`, where each
     exists. Commits only on the local one are unpushed; label them.
   - If `git rev-parse --is-shallow-repository` prints `true`, history may be
     cut off. Say so.

2. **List the commits.**
   `git log <refs> --since=<start> --until=<end> --no-merges --format='%h %cI %an %s' --shortstat`
   - No commits: say it was a quiet week, still do step 6, and stop there.
     Don't pad the report.
   - These are commit dates, so a rebase can make old work look new. If
     author dates (`%aI`) are much older, mention it.

3. **Measure the net change.** Find the last commit before the period with
   `git rev-list -1 --first-parent --before=<start> <ref>`, using
   `origin/<branch>`, or the local branch if it is ahead. Then run
   `git diff --stat <base> <ref>`. If there is no earlier commit, the repo is
   new this week: use the empty tree from
   `git hash-object -t tree --stdin < /dev/null` as the base.
   Leave lockfiles, generated code, and vendored files out of any judgment
   about size.

4. **Read the changes that matter.** Commit messages can be vague or wrong,
   so check the diff (`git show <sha>`) before describing:
   - the largest changes
   - everything on the risk list in step 5
   - any commit whose message doesn't say what it did

   With more than about 50 commits, group by PR or directory first and read
   a few from each group. State how many you read.

   If `gh` is installed and signed in, use
   `gh pr list --state merged --search "merged:>=<start date>"` and
   `gh pr view <n>` for the reasons behind changes. Without it, use commit
   bodies and any `#123` references.

5. **Flag what deserves a second look:**
   - Reverts, and fixes to something else changed this week
   - Database migrations and other changes that are hard to undo
   - Auth, permissions, secrets handling, CI/CD, and infrastructure
   - Public API or config changes that could break callers
   - New dependencies and major version bumps
   - Substantial logic changes with no test changes
   - Tests deleted or skipped

   A flag means "worth a look", not "this is a bug". Give the reason for
   each. If a diff contains a secret, report the file and commit, redact the
   value, and recommend rotating it.

6. **Find unfinished work:**
   - Branches with commits in the period that aren't merged:
     `git branch -a --no-merged <ref> --sort=-committerdate --format='%(refname:short) %(committerdate:iso-strict)'`.
     Squash-merged branches also show up here, so check before calling one
     unfinished.
   - `TODO`, `FIXME`, or `HACK` lines added in the net diff.
   - Uncommitted files (`git status --short`), as a count and paths only.

7. **Group into themes.** Use 2–5 themes named for the outcome ("Faster
   checkout"), not the file type ("Backend changes"). Put small chores on
   one line at the end. A quiet week can have one theme.

If you can't tell why something changed, write "reason not stated". Don't
invent one. Name authors where it helps someone know who to ask, but don't
rank people or count commits per person, and leave out email addresses.

## Output format

Leave out any section that would be empty, except "Not checked".

```
# Code digest: <repo>, <start> – <end> (UTC)

**In short:** <1–3 sentences: the main thing that happened, and anything to act on>

**Size:** <N> commits (<n> unpushed), <N> files, +<added> / −<removed>, branch `<branch>` at `<sha>`

## What changed
### <Theme>
<1–3 sentences: what is different now, and why> (`<sha>`, PR link)

**Also:** <small chores, one line>

## Worth a second look
- **<change>** (`<sha>`, `<file>`): <why it's flagged> → <suggested check>

## Still in progress
- <branch, new TODO, or uncommitted work>

## Not checked
- <e.g. PR descriptions: `gh` not installed; read 20 of 84 commits in full>
```

## Delivery

Return the digest as the final message. Don't write a file unless the prompt
asks for one.
