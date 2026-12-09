# {{Alert or failure mode}}

- **Alert name(s):** {{exact alert name as it appears in the pager}}
- **Services:** {{service names from context/services.md}}
- **Severity guide:** {{when this is SEV1 vs SEV2 vs SEV3}}

## What it means
{{One or two sentences: what condition fires this, and why it matters.}}

## Diagnose (read-only)
1. {{Check, with exact command or query}}
2. {{...}}

## Common causes
| Cause | How to recognize it |
|-------|---------------------|
| {{e.g. bad deploy}} | {{error spike starts within minutes of a rollout}} |

## Mitigate (human-run)
1. {{Action}}: `{{exact command}}`. Risk: {{...}}
2. {{...}}

## Escalate
{{Who to page, and when.}}
