---
name: deploy-verify
description: Post-deploy health check. Compares a service's metrics, logs, and pod state after a rollout against its pre-deploy baseline, and returns PASS / WARN / FAIL with evidence plus a rollback recommendation if needed. Use after a deploy finishes, from a CD pipeline hook, or when someone asks "did the <service> deploy go OK?".
---

# Deploy verification

Decide whether a deploy is healthy by comparing the window after it against
a baseline before it. Return a verdict a human (or a pipeline) can act on.

The rules in `CLAUDE.md` apply. You never roll back yourself; you recommend
it with the exact command.

## Inputs

The prompt should give you these. If anything is missing, look it up from
deploy history and say that you did.
- **Service** and **environment / cluster / namespace**
- **Version** deployed (image tag, commit SHA, or Helm revision)
- **Deploy finished at** (UTC). If not given, take the time the rollout
  completed from deploy history.

**Read first:** the service's entry in `context/services.md` for its SLOs,
dashboards, and key endpoints.

## Windows

- **Baseline:** the 30 min before the deploy started, plus the same 30 min
  one week earlier, to account for daily traffic patterns.
- **Observation:** from deploy finish to now, at least 10 min. If less than
  10 min has passed, report `WAIT` with the time to re-check.

## Checks

| # | Check | FAIL if | WARN if |
|---|-------|---------|---------|
| 1 | Rollout complete | Pods not all on new version, or rollout stuck | Rollout took > 2× its usual time |
| 2 | Pod health | CrashLoopBackOff, OOMKilled, or restarts > 0 on new pods | Readiness flapping |
| 3 | Error rate (5xx / failed jobs) | > 2× baseline **and** above SLO threshold | > 1.5× baseline |
| 4 | Latency p95 / p99 | p99 > SLO threshold | p95 > 1.3× baseline |
| 5 | Traffic | Drops > 30% vs baseline (could be failing health checks or routing) | Drops > 15% |
| 6 | Saturation (CPU, memory, connection pools, queue depth) | Any resource at its limit | > 1.3× baseline |
| 7 | New log errors | New error signature at high volume | Any new error signature |
| 8 | Downstream dependencies | A dependency's error rate rose with this deploy | — |

Tune these thresholds per service in `context/services.md` if the defaults
don't fit.

For new error signatures, compare the top error messages after the deploy
against the baseline. List anything that didn't appear before.

## Verdict

- **PASS**: no FAILs, no WARNs.
- **WARN**: no FAILs and at least one WARN. Recommend whether to re-check
  later, and when.
- **FAIL**: any FAIL. Recommend a rollback with the exact command (for
  example `helm rollback <release> <prev-revision> -n <ns>` or
  `argocd app rollback <app> <id>`), marked **requires human approval**.
- **WAIT**: not enough observation time yet.

## Output format

```
## Deploy verify: <service> <version> — PASS / WARN / FAIL / WAIT

**Env:** <cluster/ns>   **Deployed:** <UTC>   **Observed:** <minutes> min   **Previous version:** <version>

| Check | Result | Baseline | Now | Source |
|-------|--------|----------|-----|--------|

### Notable findings
- <new error signatures, anomalies, with evidence>

### Recommendation
<keep / re-check at <UTC> / roll back: `<command>` (requires human approval)>

### Not checked
- <checks skipped and why>
```
