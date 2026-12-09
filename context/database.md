# Databases

Facts about data stores that some agents need. Never put credentials or
connection strings with passwords here.

> Template: replace the example entry with your real databases.

---

## {{db-name}}

- **Engine / version:** {{e.g. PostgreSQL 16 on RDS}}
- **Owner:** {{team}}
- **Primary:** {{host or instance id}}   **Replicas:** {{list, with region}}
- **Used by:** {{services}}
- **Read-only access for agents:** {{e.g. role `agent_ro` with `pg_monitor`, via IAM auth, or "none: use metrics only"}}
- **Agent connection:** {{`PGSERVICE` name, e.g. `orders-replica-ro`. Credentials live in the runner's `~/.pg_service.conf` / `~/.pgpass` or come from IAM auth, never in this repo.}}
- **pg-collector:** script {{path to `pg_collector.sql` for this PG major version, e.g. `~/tools/pg-collector/pg16/pg_collector.sql` from tag `<tag>`}}; run against {{replica host, or "primary only"}}
- **Metrics:** {{dashboard URL; key metrics: connections, replication lag, CPU, IOPS, slow queries}}
- **Normal ranges:** {{e.g. connections 200–400 of max 1000; replication lag < 1s}}
- **Backups:** {{schedule, retention, where to check the last success}}
- **Failover:** {{automatic / manual; runbook link}}
- **Known quirks:** {{e.g. vacuum runs Sundays 03:00 UTC and raises IOPS}}
