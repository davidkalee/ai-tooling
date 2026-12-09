---
name: {{agent-name}}
description: {{What this agent does and when to use it, in 1–3 sentences. Claude uses this text to pick the skill, so name the triggers, e.g. "Use when an alert fires" or "Use on a weekly schedule".}}
---

<!--
New agent template. To use it:
  1. Copy to .claude/skills/<agent-name>/SKILL.md (folder name = `name` above).
  2. Fill in every {{placeholder}} and delete this comment.
  3. Keep shared facts in CLAUDE.md or context/. Put only what this agent
     alone does here.
-->

# {{Agent title}}

{{One paragraph: the job, who reads the output, and what "done" looks like.}}

The rules in `CLAUDE.md` apply. {{State any write this agent is allowed,
e.g. "This agent may write files under reports/". Pushing and opening PRs
are never allowed. If there's no allowed write, delete this sentence: the
agent is read-only.}}

## Inputs

- {{What the prompt must give, and the default if it doesn't}}

**Read first:** {{context/ files and runbooks this agent needs}}

## Steps

1. {{...}}
2. {{...}}

## Output format

```
{{The exact structure of the result. Fixed formats make scheduled runs
comparable and easy to skim.}}
```

## Delivery

{{Where the result goes: final message only, a file in reports/, or a
channel post.}}
