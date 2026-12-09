# Services

Facts about each service that some agents need: ownership, dependencies,
SLOs, and where to look. Agents read this file on demand, so keep each entry
short and factual. Copy the block below for each service.

> Template: replace the example entry with your real services.

---

## {{service-name}}

- **Owner:** {{team}} ({{slack channel}}, on-call: {{schedule}})
- **Tier:** {{1 = customer-facing critical, 2 = important, 3 = internal}}
- **Runs on:** {{cluster / namespace / deployment name, or serverless function / VM group}}
- **Deploys via:** {{e.g. ArgoCD app `api-prod`, Helm release `api` in ns `api`}}
- **Depends on:** {{e.g. postgres-main, redis-cache, payments-api (external)}}
- **Depended on by:** {{e.g. web-frontend, mobile-bff}}
- **Dashboards:** {{URL}}
- **Key endpoints:** {{e.g. `POST /v1/orders`, `GET /healthz`}}
- **Runbooks:** {{e.g. `runbooks/api-high-error-rate.md`}}

**SLOs**

| SLO | SLI (query) | Target | Window |
|-----|-------------|--------|--------|
| Availability | {{e.g. `sum(rate(http_requests_total{job="api",code!~"5.."}[5m])) / sum(rate(http_requests_total{job="api"}[5m]))`}} | {{99.9%}} | {{28d}} |
| Latency | {{e.g. p99 of `POST /v1/orders` < 500ms}} | {{99%}} | {{28d}} |

**Deploy-verify overrides (optional):** {{e.g. error-rate FAIL at 1.5× baseline; ignore traffic drop on weekends}}

**Known quirks:** {{e.g. nightly batch at 02:00 UTC spikes latency, so don't alert on it}}
