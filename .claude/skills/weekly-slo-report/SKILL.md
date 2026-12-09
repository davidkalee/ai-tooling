---
name: weekly-slo-report
description: Weekly SLO and error-budget report across services. For the last 7 days it computes SLO attainment, error budget remaining and burn rate per service, lists the incidents that consumed budget, and flags services at risk. Use on a weekly schedule or when asked for an SLO / reliability summary.
---

# Weekly SLO report

Produce a one-page reliability summary for the last 7 days that an
engineering manager can read in two minutes, and that flags which services
need attention.

The rules in `CLAUDE.md` apply.

## Inputs

- **Period:** the last 7 full days ending at 00:00 UTC today, unless the
  prompt gives another range.
- **Services:** every service in `context/services.md` that has an SLO,
  unless the prompt names a subset.

**Read first:** `context/services.md` for each service's SLOs (target, SLI,
and window) and owner. If a service lists no SLO, put it under "No SLO
defined". Don't invent one.

## Steps

1. **For each SLO**, compute over the period and over its rolling window
   (usually 28 or 30 days):
   - SLI attainment (e.g. 99.93%) against target (e.g. 99.9%)
   - Error budget remaining for the rolling window, in % and in minutes or
     requests
   - Burn rate this week (1.0 = on pace to exactly use the budget)
2. **Classify** each service:
   - 🔴 **At risk**: budget exhausted, or this week's burn rate > 2
   - 🟡 **Watch**: budget < 25% remaining, or burn rate 1–2
   - 🟢 **Healthy**: everything else
3. **Attribute budget burn:** match large drops in the SLI to incidents,
   deploys, or upstream outages in the same window. Link the incident or
   postmortem where one exists.
4. **Trend:** compare with the previous week's report if one is available
   (see Output). Note services whose status changed.

Show your query for each SLI once, in the appendix, so the numbers can be
reproduced.

## Output format

```
# SLO report: <start date> – <end date> (UTC)

**Summary:** <1–2 sentences: overall health, the one thing to act on>

| Service | SLO | Target | 7d actual | Budget left (rolling) | Burn rate | Status | Δ vs last week |
|---------|-----|--------|-----------|-----------------------|-----------|--------|----------------|

## At risk / watch
### <service>
- What burned budget: <incident/deploy/cause, with links>
- Owner: <team>   Suggested action: <e.g. freeze risky deploys, prioritize fix X>

## Incidents this week
- <UTC date> — <title> — <services> — <budget consumed>

## No SLO defined
- <services>

## Appendix: queries
- <service/SLO>: `<query>`

## Not checked
- <data gaps>
```

## Delivery

{{Where the report goes. Examples: write to `reports/slo/<YYYY-MM-DD>.md`
(agents can't push or open PRs in this repo, so a human publishes it); post
to #reliability; or return it as the final message for the scheduler to
deliver. Until this is filled in, return it as the final message only.}}
