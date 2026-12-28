# ai-tooling

One shared repo for all our Claude ops agents:

- `CLAUDE.md` holds the facts and rules **every** agent needs.
- Each agent is a **skill**, which holds only what that agent does.
- Each scheduled task clones this repo, and its prompt names its skill.

```
ai-tooling/
├── CLAUDE.md                     # Shared facts + rules: environments, tools, read-only policy
├── .devcontainer/                # Go and Rust dev environments for VS Code
├── .claude/
│   ├── settings.json             # Shared deny rules (mutating kubectl/helm/terraform, push/PR, secret files)
│   └── skills/
│       ├── sre-triage/SKILL.md          # Alert / incident triage playbook
│       ├── deploy-verify/SKILL.md       # Post-deploy health check playbook
│       ├── weekly-slo-report/SKILL.md   # Weekly SLO / error-budget report playbook
│       ├── weekly-code-digest/SKILL.md  # Weekly "what changed in this repo" digest
│       └── pg-collector/
│           ├── SKILL.md                 # Helper: Postgres diagnostics, used by sre-triage
│           └── README.md                # Human setup: psql, script, read-only role, pgpass paths
├── context/                      # Facts only some agents need (read on demand)
│   ├── services.md               # Owners, dependencies, SLOs, dashboards
│   └── database.md               # Data stores, replicas, backups
├── runbooks/                     # One file per alert; agents cite them, humans run them
│   └── _template.md
├── runner/                       # Service that will run skills on AgentCore Runtime
│   ├── go/                       # The version being built first
│   └── rust/                     # Same server so far; to be continued after Go
└── templates/
    └── SKILL.template.md         # Starting point for a new agent
```

## Set up

Fill in every `{{placeholder}}` in `CLAUDE.md`, `context/`, and the skills
you use. Agents treat an unfilled placeholder as "unknown" and say so,
rather than guessing.

Some skills need extra setup on the machine that runs the agents. That
setup is described in a `README.md` next to the skill:

- **pg-collector:** psql, the script, a read-only database login, and
  connection files. See
  [.claude/skills/pg-collector/README.md](.claude/skills/pg-collector/README.md).

### Docker (Windows)

Docker runs inside WSL, installed from Ubuntu's `docker.io` package. It
starts by itself whenever WSL starts. Run these commands in a WSL terminal,
not PowerShell.

Start it:

```
sudo systemctl start docker
```

Stop it until the next start (the socket would otherwise restart it):

```
sudo systemctl stop docker.socket docker.service
```

Check that it's running with `docker info`.

### Dev container (Windows)

`.devcontainer/` gives VS Code a Linux environment with Go or Rust installed,
so you don't need either on Windows. It needs Docker running and two VS Code
extensions: **WSL** and **Dev Containers**.

1. In a WSL terminal, open the repo: `code /mnt/c/Users/<you>/dev/ai-tooling`
2. In VS Code, press F1, run **Dev Containers: Reopen in Container**, and
   pick Go or Rust.
3. Check it in the VS Code terminal: `go version` or `cargo --version`

After changing `devcontainer.json`, run **Dev Containers: Rebuild
Container**.

## Run an agent

Interactively, from this folder:

```
claude "Use the sre-triage skill. Alert: HighErrorRate on api in prod-us-east-1, fired 14:02 UTC."
```

As a scheduled task, point it at this repo and name the skill in the
prompt:

| Task | Schedule | Prompt |
|------|----------|--------|
| Weekly SLO report | Mon 09:00 UTC | `Use the weekly-slo-report skill for all services.` |
| Weekly code digest | Mon 09:00 UTC | `Use the weekly-code-digest skill. Repo: <path>.` |
| Deploy verification | After each deploy (CD hook) | `Use the deploy-verify skill. Service: <svc>, env: <env>, version: <ver>, finished: <UTC>.` |
| Alert triage | On alert (webhook) | `Use the sre-triage skill. Alert payload: <payload>` |

## Runner

`runner/` is the start of a hosted version: a container for Amazon Bedrock
AgentCore Runtime. There's a Go version in `runner/go/`, which is being built
first, and a Rust one in `runner/rust/`. Both are only an HTTP server so far:
`POST /invocations` doesn't run a skill yet.

In a WSL terminal, from the repo root:

```
docker build -f runner/go/Dockerfile -t ai-tooling-runner-go .
docker run --rm -p 8080:8080 ai-tooling-runner-go
```

For the Rust version, use `runner/rust/Dockerfile` and another image name.

In another terminal:

```
curl localhost:8080/ping
curl -H 'content-type: application/json' -d '{"repo":"owner/name"}' localhost:8080/invocations
```

To run the tests, open the matching dev container:

- **Go**, from `runner/go/`: `go test -race ./...`
- **Rust**, from `runner/rust/`: `cargo test`. Also
  `cargo run --example rig_tool_call`, which checks tool calls on Bedrock and
  needs AWS credentials.

## Add an agent

1. Copy `templates/SKILL.template.md` to `.claude/skills/<name>/SKILL.md`.
2. Fill it in. Put shared facts in `CLAUDE.md` or `context/`, not in the
   skill.
3. If the agent needs a fact no other agent needs, add a file to `context/`
   and point to it from the skill's "Read first" line.

## Safety model

- **Instructions:** `CLAUDE.md` makes every agent read-only by default.
  State-changing actions are written up as recommendations for a human.
- **No pushes or PRs:** agents never run `git push` or create pull requests.
  A human does both.
- **Enforcement:** `.claude/settings.json` blocks the most dangerous commands,
  `git push`, PR creation, and secret-file reads, whatever an agent decides. This is a backstop, not a
  complete list. Pattern matching can be sidestepped by unusual command
  forms, so the credentials you give agents should be read-only too (for
  example a Kubernetes `view` role and a read-only cloud IAM role).
- **Personal overrides:** put them in `.claude/settings.local.json`, which is
  gitignored.

## TODO

- [ ] Implement Datadog log scanning in `sre-triage` skill.
- [ ] Add a `cve-triage` skill.
- [ ] Add evals.
- [ ] Add a runner example in `runner/`: a webhook receiver that maps events
      to skills, and a worker that runs the skill headless and posts the
      result. Decide first: hosting (Lambda receiver + Fargate worker, or
      EC2) and `claude -p` vs the Agent SDK. Needs a read-only allow list in
      `.claude/settings.json` so unattended runs aren't blocked.
