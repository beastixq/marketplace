# Marketplace agent guidance

Current API: `/api/v2` only; `api/openapi.yaml` is authoritative. Go monolith,
PostgreSQL, Redis, server-rendered MPA and TUI over the same typed HTTP client.
WebLab#1–#3 and TAD coursework are distinct; preserve `ppo-final` and historical
lab branches. WebLab#4 begins from the integrated main. Do not implement future
labs incidentally.

## Skills and working rules

- Before choosing a module boundary or interface, or adding a wrapper, read
  `mattpocock-skills:codebase-design` and apply its deletion test. Check whether
  the complexity disappears or moves to the callers.
- Before implementing a feature that spans components or adds a mode, dependency,
  or tool, read and apply `caveman:lean-build`. Tie the new code to a current
  acceptance criterion or a reproduced limitation, and check whether an existing
  tool already meets the need.

- Use the rules in [development](docs/agent-development.md#go-and-clean-code)
  and the [architecture](docs/architecture.md) before implementation. For a new
  cross-layer pattern, apply [review gates](docs/agent-development.md#implementation-and-review-gates).
- Work directly by default; use specialist agents only when useful and authorized.
  `superpowers:subagent-driven-development` only by explicit user request.
- Preserve user changes. Commit verified, logically complete checkpoints during
  authorized tasks. Russian past-tense subjects; inspect diff and index.
- Ask before consequential changes to contracts, schema, ADR or shared data;
  handle routine implementation choices and continue independent work.
- Model policy: gpt-6.1-sol/high by default; independent review xhigh; an explicit
  user model choice overrides defaults. Keep `.codex/config.toml` and 6 specialist
  profiles aligned with this file.
- Use [Learning Mode](docs/learning-mode.md) when requested. Student owns novel
  reasoning and consequential architecture decisions.
- For each AI-track lab, record task → plan → artifact → check → review →
  correction in AI_REVIEW.md with actual model, evidence and user decisions.
  Change agreed contracts first; distinguish implementation from personal acceptance.
  Never include real credentials or personal data in prompts or committed evidence.
- Interface text must address the consumer's task; history, verification and
  internal implementation details belong in project docs.

## Read before the relevant task

| Task | Source |
| --- | --- |
| Current layout | [project map](docs/project-map.md) |
| Code style, layers, startup, review | [development](docs/agent-development.md), [style](docs/style-guide.md) |
| Contract/API/Swagger | [OpenAPI](api/openapi.yaml), [API design](docs/openapi-spec.md) |
| Orders/payment/cache | [lifecycle](docs/order-lifecycle.md), [payment](docs/payments.md), [cache](docs/cache.md) |
| Database | [database](docs/database.md), [schema](docs/db-schema.md) |
| Startup and test infrastructure | [setup](docs/setup.md), [testing](docs/testing.md) |
| Coursework requirements and decisions | [assignment](WEB_labs/WebLabs_2026_AI_transformation.docx.pdf), [ADR](docs/ADR.md), [coursework context](docs/agent-coursework.md) |
| WebLab#3 after compaction | [plan and current ledger](weblab3plan.md), [AI review](AI_REVIEW.md) |
| Open issues | [known issues](docs/known-issues.md), [ideas](docs/ideas.md) |

Prefer targeted reads and avoid generated mocks, large reports, unrelated lab
artifacts and real credentials. Preserve explicit user decisions and use actual
verification evidence. See [development rules](docs/agent-development.md) for details.
