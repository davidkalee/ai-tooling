# pg-collector setup

This is setup for humans. The agent's instructions are in
[SKILL.md](SKILL.md).

The skill runs [awslabs/pg-collector](https://github.com/awslabs/pg-collector)
against a Postgres database in a read-only session. Before an agent can use
it, each machine that runs agents needs four things: the psql client, the
script, a read-only database login, and a named connection.

## 1. Install the psql client

`psql` must be on `PATH`. On Windows, the PostgreSQL installer's
"Command Line Tools" component is enough; you don't need the server. Check
with:

```
psql --version
```

## 2. Download the script

Since PostgreSQL 13, pg-collector has **one script per major version**, each
on its own branch or release tag. The `main` branch is for PG 12 and older.
For each database, download `pg_collector.sql` from the tag that matches the
server's major version, and record which tag you used.

Keep the scripts outside this repo, for example:

| OS | Example path |
|----|--------------|
| Linux / macOS | `~/tools/pg-collector/pg16/pg_collector.sql` |
| Windows | `C:\Users\<you>\tools\pg-collector\pg16\pg_collector.sql` |

## 3. Create a read-only login for agents

Run this as an admin, in the target database. Replace the names, and choose
the password yourself:

```sql
CREATE ROLE agent_ro LOGIN PASSWORD '<choose one>';
GRANT CONNECT ON DATABASE <dbname> TO agent_ro;
GRANT pg_monitor TO agent_ro;                          -- stats and activity views (PG 10+)
ALTER ROLE agent_ro SET default_transaction_read_only = on;
```

- **Read-only twice over:** the `ALTER ROLE … read_only` line makes the role
  itself read-only, in addition to the per-session setting the skill uses.
- **RDS IAM auth:** instead of a password, `GRANT rds_iam TO agent_ro;`. See
  the note in step 4 about tokens.
- **Missing sections are expected:** pg-collector doesn't document the
  privileges it needs. With `pg_monitor`, a few report sections (such as
  `pg_hba.conf`) may come back empty. Try it on a non-production database
  first.

## 4. Set up a named connection

The agent connects with `PGSERVICE=<name>`, so it never sees a host, user,
or password on its command line. The two files live in different places on
each OS:

| File | Linux / macOS | Windows |
|------|---------------|---------|
| Service file | `~/.pg_service.conf` | `%APPDATA%\postgresql\.pg_service.conf` |
| Password file | `~/.pgpass` | `%APPDATA%\postgresql\pgpass.conf` |

`%APPDATA%` is usually `C:\Users\<you>\AppData\Roaming`. Create the
`postgresql` folder if it doesn't exist. On Windows, psql ignores a
`.pgpass` in your home folder, even under Git Bash.

**Service file** (one block per database):

```ini
[orders-replica-ro]
host=orders-replica.abc123.us-east-1.rds.amazonaws.com
port=5432
dbname=orders
user=agent_ro
sslmode=require
```

**Password file** (one line per connection, in the form
`host:port:database:user:password`):

```
orders-replica.abc123.us-east-1.rds.amazonaws.com:5432:orders:agent_ro:<password>
```

- **Linux / macOS:** run `chmod 600 ~/.pgpass`, or psql ignores the file.
- **Custom locations:** you can point `PGSERVICEFILE` or `PGPASSFILE` at
  other paths. Claude is blocked from reading the default password-file
  paths only, so if you move it, add a `Read(...)` deny rule for the new
  path to [.claude/settings.json](../../settings.json).
- **IAM auth:** generate the token in a small wrapper script that sets
  `PGPASSWORD` and then runs psql, so the token never shows up in the
  agent's commands or output.

## 5. Record it in `context/database.md`

For each database, fill in **Agent connection** (the service name) and
**pg-collector** (script path, and whether to run it on a replica or the
primary) in [context/database.md](../../../context/database.md). The skill
skips any database that still has `{{placeholders}}`.

## 6. Test it by hand

Check that the connection works and is read-only. This should print `on`:

```
psql "service=orders-replica-ro" -X -c "SHOW default_transaction_read_only"
```

Then run the script the way the agent does.

Linux / macOS / Git Bash:

```bash
PGOPTIONS="-c default_transaction_read_only=on -c statement_timeout=30s" \
PGSERVICE=orders-replica-ro \
psql -X -f ~/tools/pg-collector/pg16/pg_collector.sql
```

PowerShell:

```powershell
$env:PGOPTIONS = "-c default_transaction_read_only=on -c statement_timeout=30s"; $env:PGSERVICE = "orders-replica-ro"; psql -X -f "$HOME\tools\pg-collector\pg16\pg_collector.sql"
```

**Report location:** the script writes
`pg_collector_<db>-<timestamp>.html` to `/tmp` by default. On Windows that
means `C:\tmp` on the current drive, and the folder must exist. Newer
versions may accept `-v outdir=<folder>`, but check that yours does.

**Expected errors:** a missing `pg_stat_statements`, permission-denied
errors on single views, and Aurora cluster-cache errors are normal. The
report still gets written.
