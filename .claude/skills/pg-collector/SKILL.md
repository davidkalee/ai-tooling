---
name: pg-collector
description: Run AWS pg-collector (awslabs/pg-collector) against a PostgreSQL / RDS / Aurora database in a read-only session, then pull out the findings that matter for the symptom at hand (connections, locks, vacuum and bloat, wraparound, replication lag, top SQL). Use during triage when a Postgres database is a suspect, e.g. connection errors, timeouts, slow queries, replica lag, or storage growth. Other skills such as sre-triage call it.
---

# pg-collector

[pg-collector](https://github.com/awslabs/pg-collector) is a single psql
script that queries Postgres catalogs and statistics views and writes one
HTML report. That report covers config, sessions, vacuum, bloat, wraparound,
replication, `pg_stat_statements`, and Aurora-specific data, and opens with
an automated **Observations** section.

The rules in `CLAUDE.md` apply. This skill only reads from the database.

## Before you run it

Look up the target database in `context/database.md` and get:
- **Script path:** the `pg_collector.sql` that matches the server's **major
  version**. Since PG 13 there is one script per major version, on its own
  branch or tag; `main` is PG ≤ 12. If the version doesn't match, stop and
  report it.
- **Agent connection:** a `PGSERVICE` name or equivalent. Credentials live
  in the runner's service and password files or come from IAM auth. Those
  files are `~/.pg_service.conf` / `~/.pgpass` on Linux and macOS, and
  `%APPDATA%\postgresql\.pg_service.conf` / `pgpass.conf` on Windows; see
  [README.md](README.md). **Never type, print, or read a password**, and
  don't open those files. If no agent connection is configured, stop and
  say so.
- **Which instance to run on:** a replica where possible. Use the primary
  only when the problem is on the primary, such as write load, locks, or
  replication slots.

If any of these are still `{{placeholders}}`, skip pg-collector and say
why in your report.

## Run

Force the session to be read-only and bound every query's runtime:

```bash
PGOPTIONS="-c default_transaction_read_only=on -c statement_timeout=30s" \
PGSERVICE=<service> \
psql -X -v ON_ERROR_STOP=0 -f <path/to/pg_collector.sql>
```

- **`default_transaction_read_only=on`:** makes Postgres reject any write
  attempt, whatever the script contains.
- **`statement_timeout=30s`:** keeps one slow catalog query (common with
  tens of thousands of tables) from piling load on a database that's
  already struggling. A cancelled statement leaves a gap in the report; the
  script carries on.
- **`-X`:** skips the runner's `~/.psqlrc`.
- **Report location:** the script writes
  `pg_collector_<db>-<timestamp>.html`, by default to `/tmp`. If the
  script version supports it, add `-v outdir=reports/pg-collector` (that
  folder is gitignored). Note the path in your output.

**Errors you can ignore:** missing `pg_stat_statements`, permission denied
on individual views (the agent role isn't a superuser), and Aurora cluster
cache errors. Record which sections came back empty.

## Read the report

The HTML file is large. Don't read it whole.

1. Find the **Observations** section first (search the file for
   `Observations`). It lists the health checks that failed.
2. Then read only the sections that match the symptom:

| Symptom | Sections |
|---------|----------|
| Connection errors / pool exhaustion | Sessions/connections, DB parameters (`max_connections`), Users and roles |
| Slow queries / high CPU | `pg_stat_statements` (top SQL), DB load, Wait events (Aurora), Unused / duplicate / invalid indexes, FK without index |
| Locks / stuck writes | Sessions (blocked / idle in transaction), Orphaned prepared transactions |
| Storage growth / bloat | Table and index size, Fragmentation (bloat), TOAST, Temp files (top SQL), Vacuum and statistics |
| Autovacuum / wraparound risk | Transaction ID and Multixact wraparound, Vacuum and statistics, tables with autovacuum off |
| Replica lag | Replication, replication slots (inactive slots), Reader replica lag (Aurora) |
| After a parameter change | DB parameters, parameters pending restart |

## Output

Return a short block that the calling skill can paste into its Evidence
section:

```
### Postgres: <db> (<instance>, PG <version>) — pg-collector @ <UTC>
- <finding> (section: <name>)
- ...
Report: <path to HTML>   Empty/failed sections: <list or none>
```

**Sensitive output:** the report can contain role names, `pg_hba.conf`
rules, and query text. Quote only what supports a finding, redact literals
that look like customer data, and never commit the HTML file.
