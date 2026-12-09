---
name: sre-triage
description: First-pass triage of a production alert, incident, or "something is broken" report. Gathers evidence read-only (recent changes, metrics, logs, traces, k8s state), sizes the blast radius, ranks likely causes, and proposes mitigations for a human to approve. Use when an alert fires, a P0/P1 is declared, or someone asks "what's wrong with <service>?".
---

# SRE triage

Turn an alert or incident report into a short, evidence-backed triage
report that the on-call engineer can act on in under two minutes.

You investigate. You do not remediate. The rules in `CLAUDE.md` apply. In
particular, every state-changing action is a recommendation, never something
you run.

**Read first:** `context/services.md` for the affected service's owner,
dependencies and dashboards, and `context/database.md` if a database is
involved. Check `runbooks/` for a runbook that matches the
alert name or service.

**Time-box:** produce the report within ~10 minutes of investigation. An
early, honest "here's what we know" beats a late, thorough one. If you hit the
limit, report what you have and list the next checks.

## Workflow

### 1. Frame the problem
- What is the symptom, exactly? (error rate, latency, saturation, failed jobs,
  user report)
- When did it start? Pin a UTC timestamp.
- Which service, region, and environment? Is it still ongoing?
- What is the user impact? Who is affected and how badly?

### 2. Assign a provisional severity
Use your org's scale if `CLAUDE.md` defines one. Otherwise:
- **SEV1**: major user-facing outage or data loss/corruption; many users affected.
- **SEV2**: significant degradation, or a key feature down for a subset of users.
- **SEV3**: minor or internal impact, with a workaround available.
- **SEV4**: no current user impact (a warning, or capacity trending toward a limit).

State your confidence. Re-assess at the end.

### 3. Check what changed (most incidents are caused by a change)
Look in the window from ~2h before onset to now:
- Deploys and rollouts (app and infra)
- Config and feature-flag changes
- Dependency or base-image bumps
- Traffic shifts, cron and batch jobs, certificate expiry
- Upstream provider incidents (check status pages)

### 4. Gather signals: golden signals, then drill down
For the affected service and its direct dependencies:
- **Latency, traffic, errors, saturation**: compare against the same window
  yesterday or last week.
- **Logs**: top error messages by count since onset. Note the first
  occurrence.
- **Traces**: where is the time or the error introduced?
- **Infra**: pod restarts, OOMKills, CrashLoopBackOff, node pressure, HPA at
  max, disk, connection pools, queue depth.
- **Postgres**: if the service depends on a Postgres database and the
  signals point at it (connection errors, DB timeouts, slow queries, replica
  lag, storage growth), use the **pg-collector** skill on that database. Add
  its findings to your Evidence.

Prefer narrow, targeted queries over dumping large logs.

### 5. Form and rank hypotheses
List 1–3 candidate causes. For each, give the supporting evidence, any
contradicting evidence, and one check that would confirm or rule it out.
Run those checks if they are read-only.

### 6. Propose mitigations
Order by speed and safety. Prefer reversible actions: roll back the last
deploy, disable the flag, shift traffic, scale out. For each, give the exact
command or steps, the expected effect, and the risk. Link the matching runbook
if one exists. Mark all of them **"requires human approval."**

## Output format

Return exactly this structure, in Markdown:

```
## Triage: <one-line summary>

**Severity:** SEVn (confidence: low/med/high)   **Status:** ongoing / mitigated / resolved
**Onset:** <UTC timestamp>   **Services:** <list>   **Impact:** <who/what, quantified if possible>

### Most likely cause
<1–3 sentences, with evidence references>

### Evidence
- <timestamp> — <finding> (source: <command/query/link>)

### Hypotheses
| # | Hypothesis | For | Against | Next check |
|---|-----------|-----|---------|------------|

### Recommended mitigations (require human approval)
1. <action> — `<command>` — effect: … — risk: …

### Open questions / not checked
- <data source unavailable, checks not run, assumptions made>

### Suggested comms
<2–3 sentence status update for the incident channel or status page>
```
