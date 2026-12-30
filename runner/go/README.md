# Runner

A small Go service that runs one of this repo's skills without anyone at the
keyboard. It's built for Amazon Bedrock AgentCore Runtime, but it's an ordinary
container, so it runs anywhere Docker does.

Its only tools are for git, so `weekly-code-digest` is the one skill it can
run properly today.

## How it works

1. `POST /invocations` names a repo. The runner replies right away and does
   the work in the background. Meanwhile `GET /ping` answers
   `HealthyBusy`, so AgentCore keeps the container alive.
2. It clones the repo into temporary storage, which it deletes afterwards.
3. It gives the model the rules in `CLAUDE.md`, the files in `context/`, the
   skill, and five read-only git tools.
4. The model asks for tools, the runner runs them, and this repeats until the
   model writes its report.
5. It emails the report through Amazon SES. Without the email settings, or if
   sending fails, the report goes to the logs instead, where anyone who can
   read the logs can read it.

If a run fails before there is a report, the error is only in the logs.

```
runner/go/
├── main.go             # Settings and startup
├── Dockerfile          # Production image; build it from the repo root
└── internal/
    ├── server/         # The two endpoints and request checks
    ├── agent/          # Loads the skill, runs the agent loop, delivers the report
    ├── gitrepo/        # Cloning and the git tools
    ├── email/          # Turns the report into HTML and sends it
    ├── tool/           # What a tool is; new kinds of tools build on this
    └── strictjson/     # JSON decoding that rejects unknown fields
```

## Settings

All settings are environment variables. The runner won't start if a required
one is missing.

| Setting | What it is |
|---------|------------|
| `SKILL` | Skill to run, e.g. `weekly-code-digest`. Required. |
| `MODEL_ID` | Bedrock model or inference profile ID, e.g. `us.anthropic.claude-sonnet-5-5`. It must support tools in the Converse API. Required. |
| `AWS_REGION` | Region for Bedrock and SES. Required, unless your AWS profile sets one. |
| `EMAIL_FROM` | Sender, e.g. `Code digest <digest@example.com>`. Must be verified in SES in that region. |
| `EMAIL_TO` | Who gets the report, separated by commas. Set both email settings or neither. |
| `GIT_HOST` | Where repos are cloned from: `github.com` (the default), `gitlab.com`, or `bitbucket.org`. |
| `GIT_TOKEN` | Token for that host. Only for private repos; see below. |

It also needs AWS credentials that allow:

- `bedrock:InvokeModel` for the model
- `ses:SendEmail` for the sender, if you use email

If SES is still in its sandbox, the recipients must be verified too.

### Git hosts

Each deployment uses one host, so a request can't send the token anywhere
else. To cover two hosts, run two deployments. Self-hosted servers aren't
supported yet.

Use a token that can only read the repos you need:

| Host | Token | Permission |
|------|-------|------------|
| `github.com` | Fine-grained personal access token | Contents: read-only |
| `gitlab.com` | Personal or project access token | `read_repository` |
| `bitbucket.org` | Repository access token | `repository` (read) |
| `bitbucket.org` | API token | `read:repository:bitbucket` |

A wrong or expired token fails for public repos too, so leave `GIT_TOKEN` out
if you don't need it.

## Run it locally

You need Docker (see the [main README](../../README.md#docker-windows)) and an
AWS profile set up in WSL. **Each run calls a real model and costs money.**

In a WSL terminal, from the repo root:

```
docker build -f runner/go/Dockerfile -t ai-tooling-runner-go .
docker run --rm -p 8080:8080 \
  -e SKILL=weekly-code-digest \
  -e MODEL_ID=us.anthropic.claude-sonnet-5-5 \
  -e AWS_REGION=us-east-1 \
  -e AWS_PROFILE \
  -v ~/.aws:/home/runner/.aws:ro \
  ai-tooling-runner-go
```

- **Email:** also pass `-e EMAIL_FROM=...` and `-e EMAIL_TO=...`.
- **GitLab or Bitbucket:** also pass `-e GIT_HOST=gitlab.com` or
  `-e GIT_HOST=bitbucket.org`.
- **Private repos:** set `GIT_TOKEN` in the terminal, then also pass
  `-e GIT_TOKEN`.

In another terminal:

```
curl localhost:8080/ping
curl -H 'content-type: application/json' -d '{"repo":"owner/name"}' localhost:8080/invocations
```

On GitLab, include any subgroups: `{"repo":"group/subgroup/name"}`.

## Test it

Open the [dev container](../../README.md#dev-container-windows) and run this
from `runner/go/`:

```
go test -race ./...
```

The tests need no AWS access. They use AWS's real client against local
stand-ins for Bedrock and SES.

## Design choices

- **One image, one skill per deployment.** `SKILL` is fixed when the container
  starts, so a caller can't choose another one. Each deployment can have its
  own model and permissions.
- **Not tied to one model.** Every model is called through Bedrock's Converse
  API, so changing `MODEL_ID` switches models. The one exception is prompt
  caching: Claude needs cache markers, and OpenAI's models don't accept them
  through Converse.
- **Limits on every run.** After 40 rounds of tool calls, or about 150,000
  tokens of tool results, the model is told to write up what it has. A run
  stops after 30 minutes. A container runs one job at a time.
- **The repo is treated as untrusted.** Its text could try to steer the model,
  so what the model can do is limited:
  - The git tools only read, and run no code from the repo.
  - The model never sees the git token or AWS credentials.
  - Email recipients are fixed at startup.
  - In the email, only links to the git host are clickable, and images and
    raw HTML are removed.
