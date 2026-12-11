# Marketplace agent guidance

Current API: `/api/v2` only; `api/openapi.yaml` is authoritative. Go monolith,
PostgreSQL, Redis, server-rendered MPA and TUI over the same typed HTTP client.
WebLabs and TAD coursework are distinct. WebLab#4 and WebLab#5 are complete;
the student has not yet selected a subsequent web lab. Preserve `ppo-final` and
historical lab branches. Keep implementation within the active lab's scope.

## Skills and working rules

- Deliver the smallest sufficient solution for agreed requirements. Avoid
  speculative abstractions, duplicate behavior, and unnecessary infrastructure.
  Prefer clear, idiomatic, maintainable code even when it is longer than a
  compressed alternative; preserve Clean Architecture and project style.
- Implement agreed functionality with production-quality engineering practices,
  including in coursework. Limit feature scope, not correctness, reliability,
  security, operability or maintainability. This rule takes priority over
  simplification guidance in `lean-build` and other skills. For example:
  - Use the existing configuration mechanism for tunable runtime policies
    (timeouts, limits, retry intervals, security settings), with startup
    validation. Keep genuinely invariant domain and protocol values in code.
  - Use appropriate transactions and persistent/shared state when correctness
    depends on concurrency, restarts or multiple instances; do not substitute
    process-local state merely to reduce implementation effort.
  - Handle relevant failure paths, cancellation and resource cleanup. Preserve
    real authorization and validation in tests instead of adding test-only
    bypasses.
  Reusing existing standard mechanisms for these purposes is not overengineering.
  Do not introduce speculative features, abstractions or infrastructure merely
  to imitate production deployments.
- Name code, files, configuration, profiles and runtime resources by their
  purpose, not coursework lab numbers. Keep lab identifiers in coursework
  documentation and historical compatibility surfaces.

- Before choosing a module boundary or interface, or adding a wrapper, read
  `mattpocock-skills:codebase-design` and apply its deletion test. Check whether
  the complexity disappears or moves to the callers.
- Before implementing a feature that spans components or adds a mode, dependency,
  or tool, read and apply `caveman:lean-build`. Tie the new code to a current
  acceptance criterion or a reproduced limitation, and check whether an existing
  tool already meets the need.
- Before designing, editing or reviewing a visible web interface, read the local
  [antislop core](.agents/skills/antislop/SKILL.md) and
  [antislop-ui](.agents/skills/antislop-ui/SKILL.md). Apply both only to the
  affected screens, including their visible copy. Use the approved design or
  [existing UI style](docs/style-guide.md#web-ui-style) for direction.
  Project default: apply checks during implementation and use them as criteria
  for review-only tasks. Verify the affected screens in a browser when runnable.
  Summarize the relevant checks and findings in the normal task summary.
- Use the rules in [development](docs/agent-development.md#go-and-clean-code)
  and the [architecture](docs/architecture.md) before implementation. For a new
  cross-layer pattern, apply [review gates](docs/agent-development.md#implementation-and-review-gates).
- Work directly by default; use specialist agents only when useful and authorized.
  `superpowers:subagent-driven-development` only by explicit user request.
- Preserve user changes. Commit verified, logically complete checkpoints during
  authorized tasks. Russian past-tense subjects; inspect diff and index.
- Get user approval before implementing consequential choices about which module
  owns behavior, or changes to contracts, schema, accepted ADRs or shared data.
  Also get approval before adding a dependency or tool. Briefly present the
  viable options, your recommendation and why it fits the task. Approval to
  proceed covers the agreed scope and approach. Handle routine implementation
  choices and continue independent work while approval is pending.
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
| Start or resume WebLab#5 | [agreed experiment](docs/weblab5-experiment.md), [coursework context](docs/agent-coursework.md#weblab5), [AI review](AI_REVIEW.md) |
| Open issues | [known issues](docs/known-issues.md), [ideas](docs/ideas.md) |

Prefer targeted reads and avoid generated mocks, large reports, unrelated lab
artifacts and real credentials. Preserve explicit user decisions and use actual
verification evidence. See [development rules](docs/agent-development.md) for details.
