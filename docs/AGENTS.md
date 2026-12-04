# Documentation tiers

One home per fact. State a rule in its owning tier; elsewhere, link.

| Tier | Owns |
|------|------|
| Root `AGENTS.md` | Standing engineering orders for agents (including Web UI: restrained hierarchy, short labels/tooltips, switch collapse, dirty Save, compact nums, table alignment) |
| `docs/architecture/` | Structure, naming, boundaries, diagrams |
| `docs/testing/` | Which tests to write and what they may claim |
| [`docs/user-guide/`](user-guide/README.md) | Operator-facing behavior |
| [`docs/developer-guide/`](developer-guide/README.md) | Exporters, break-glass, GitHub OAuth reverse proxy |
| `docs/reference/` | Config templates and schemas |
| `.agents/notes/` | Decision trade-offs (why), not the contract itself |

Do not restate the same rule in root AGENTS, architecture docs, and README.
