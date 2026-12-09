# Runbooks

One file per alert or failure mode, named after the alert where possible
(`api-high-error-rate.md`, `postgres-replication-lag.md`) so agents can find
them by alert name. Start from [`_template.md`](_template.md).

Agents read runbooks to choose checks and to cite mitigations. They don't run
the mitigation steps; a human does.
