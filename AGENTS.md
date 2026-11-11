# AGENTS.md

This file is the single canonical source for agent guidance for the marketplace.
Codex CLI reads `AGENTS.md` directly. The project is reused for Testing and
Debugging coursework and the Web Technologies 2026 AI track; their assignments
and completion criteria are separate.

Active project agent surfaces:
- Codex: `.codex/config.toml`, `.codex/agents/*.toml`

When changing agent guidance, keep `AGENTS.md` and the Codex surface aligned.
Application-layer rules are maintained here and in the linked documentation;
the duplicate `AGENTS.md` files in `internal/service`, `internal/repository`,
`internal/cache` and `migrations` were removed at the student's request.
The separate `DBCourseWork/AGENTS.md` retains report-specific writing rules.
Do not recreate duplicate layer instructions as incidental cleanup.

## Active Coursework Context

- Immediately after completing WebLab#3, resolve
  [TD-005: shorten agent guidance](docs/known-issues.md#td-005-shorten-agent-guidance)
  as the next required task, before starting another lab.
- Active task: WebLab#3 implementation on `lab3`, authorized on 2026-11-10.
  After compaction read [the implementation plan/progress](weblab3plan.md)
  and its active task reports before continuing. OpenAPI remains the source of
  truth; agreed amendments are listed in that plan. Implement `/api/v2`, Swagger,
  TUI and MPA over a shared HTTP client; preserve known `/api/v1` defects through
  separate usecases. Both versions share PostgreSQL and JWT signing, but only v2
  checks revocation/current role. Redis receipt cache and revoked JWT are in scope;
  versioned product caching is late, seeder demo/bulk is last. Fresh databases
  replace complex historical data backfill. Keep existing user changes and commit
  completed, verified stages according to the Git Commits rules below.
- Latest completed Web deliverable: WebLab#2 on `lab2`, external REST contract `/api/v2` and
  the complete AI-track workflow; the student finally accepted the contract on
  2026-11-10. The three-commit plan and exact 25-file set in section 11 of the
  ledger were authorized separately. After compaction, read
  [the plan/progress ledger](weblab2plan.md) before continuing. Read
  [API design, scenario mapping and checks](docs/openapi-spec.md) for this task.
  Preserve the existing `/api/v1`, MPA and unrelated local changes; no server,
  migration, SPA or deferred diagram work belongs to WebLab#2.
- This checkout continues the WebLabs work on `lab1` or later WebLab branches.
  On 2026-10-06, `lab1` was fast-forwarded from `1e503b4` to `ec1d828`, importing
  the synchronized `TAD-Lab2` version: testing work from `84df6ad` together with
  the accepted WebLab#1 updates. This synchronization does not start WebLab#2.
- `TAD-*` branches are the separate Testing and Debugging coursework track.
  Select the active assignment from the student's task and branch, not merely
  from the presence of testing tools in this shared project.
- Testing Lab1 provides component-organized unit tests, tagged PostgreSQL
  integration tests, generated service mocks, and the report/coverage workflow
  in [docs/testing.md](docs/testing.md). Test source files are component-owned;
  `artifacts/lab1/` is an ignored report directory, not an application dependency.
- Testing Lab2 is not WebLab#2. Its implementation has not started: read its
  assignment before selecting scenarios or changing the test infrastructure.
  Do not create OpenAPI, SPA, or later WebLabs artifacts for a testing task.
- The WebLabs context and accepted decisions below remain active for WebLabs
  tasks. Historical acceptance/check records are not new checks on the
  synchronized project; imported tests do not prove completion of WebLab#2.

## Goal, Scope, And Current State

- Product: an online marketplace where independent sellers publish products and
  buyers use a shared catalog, draft cart, checkout, mock payment, and reviews.
  Seller, admin, and analyst workflows also exist. PostgreSQL is the source of
  truth; Redis stores v2 revocations and caches receipts/products. The legacy
  product cache remains optional and preserves its known defects.
- The PPO baseline is preserved at tag `ppo-final`; `main` retains its earlier
  agent guidance. Work for WebLabs belongs on `lab1` or later task branches.
  Do not rewrite the baseline or assume features exist merely because a lab
  requires them.
- Selected submission path: **Backend (solo), WebLab#1–#6**. WebLab#1 includes
  rough future web screen sketches; WebLab#7–#9 are outside the chosen
  submission path unless the student later expands scope.
- Current application: one Go HTTP process serves `/api/v1/`, `/api/v2/`,
  Swagger at `/swagger/` and the MPA under `/`. TUI and MPA use the common
  typed v2 HTTP client; neither directly invokes application services. The MPA is the legacy interface for WebLab#4. A separately
  deployed SPA and its generated browser API client belong to WebLab#8.
- WebLab#2 has a checked OpenAPI 3.1.0 contract at `api/openapi.yaml`, version 2.0.0;
  final student acceptance was given on 2026-11-10; Git versioning follows the authorized
  historical draft → Money correction → canonical contract plan. `docs/openapi-spec.md`
  records resources, all four scenario maps, HTTP rationale, check commands and
  the WebLab#3 handoff. Actual checks, independent review and accepted corrections
  are recorded in `AI_REVIEW.md` and `weblab2plan.md` (active section 11).
  WebLab#3 implements the amended 51-operation contract with separate usecases,
  unrestricted numeric totals, snapshots, deadlines and transactional receipts.
  Real HTTP/PG/Redis tests and independent review are recorded in weblab3plan.md;
  student acceptance remains distinct from implementation verification.
  `docs/ADR.md` retains the two WebLab#1 decisions and the accepted v2 address
  snapshot decision; v2 uses canonical resources with role/ownership-dependent
  product views, not duplicated admin/seller CRUD paths. The v1 inventory
  and PPO diagrams remain implementation inputs, not the new contract.
- Scope changes only with the task. For documentation tasks, do not implement
  laboratory features. For later labs, follow the relevant WebLabs deliverable
  and update this context before changing code.

Vocabulary: **draft cart** = the buyer's draft order; **pending order** = an
order created by checkout with reserved stock; **MPA** = the current Go-rendered
web UI; **SPA** = the later browser client; **contract** = an approved external
API or interservice specification, not a route inventory.

## Requirements, Contracts, And Decisions

| Source | Role |
| --- | --- |
| [WebLabs 2026 assignment](WEB_labs/WebLabs_2026_AI_transformation.docx.pdf) | Normative requirements for WebLab#1–#9 and the AI track. |
| [PPO technical assignment](docs/tz.md) and [project README](README.md) | Historical PPO product context; reconcile with WebLabs before reuse. |
| [Current API inventory](docs/api-contracts.md) | Implemented JSON routes and conventions; not the approved OpenAPI 3.1 YAML required in WebLab#2. |
| [Accepted WebLab#2 contract](api/openapi.yaml) and [handoff](docs/openapi-spec.md) | External `/api/v2` design accepted on 2026-11-10, with scenarios, review and reproducible checks; implementation and runtime verification are recorded in [weblab3plan.md](weblab3plan.md). |
| [Current architecture](docs/architecture.md), [project map](docs/project-map.md), [order lifecycle](docs/order-lifecycle.md) | Verified PPO implementation context. |
| [WebLab#1 ADRs](docs/ADR.md) | Student-selected stock reservation and draft-cart decisions, with alternatives and consequences. |

The WebLab#1 review set in `README.md` includes the project brief, measurable
target requirements, four scenarios with success/error criteria and links to
requirements/entities/screens, editable diagrams, and rough screen sketches.
On 2026-09-30 the student confirmed the instructor-approved exception to the
written minimum of three processes: two BPMNs, Checkout and Fulfillment, are
sufficient. The BPMN count is closed. Fulfillment's notation and pool/lane
structure are accepted by the student. Its yEd PDF exists at
`diagrams/out/BPMN_Fulfillment.pdf` and was rendered and visually checked.
Do not redesign Fulfillment without a material error or overwrite the manual
`diagrams/src/BPMN_Fulfillment_Roman.graphml`.
ER Chen relationship gaps and checkout BPMN reservation
gaps are deferred documentation debt in `docs/known-issues.md`; do not fix them
unless requested. The separate fulfillment BPMN follows BPMN 2.0.2 with three
logical participant pools, intra-pool sequence flows and inter-pool request/
response message flows; it does not add services, queues or push notifications.
Editable yEd GraphML and descriptive `.bpmn` XML/DI are prepared. The XML passed
the official OMG XSD; 14 generator regression tests and visual checks in yEd
passed. Its three action-result gateways do not
verify physical delivery: the seller sets `delivered`, subject to access and
status checks. There is no visible delivery comment on the diagram. The two
student-selected ADRs are accepted; do not require another choice without a
new material reason. The final AI-track review records confirmed limitations,
contradictions and actual checks in `AI_REVIEW.md`. The student agreed the
minimal Use Case correction: buyer payment/cancellation and seller order
management as three goals with direct actor links. The student accepted all
four scenario success/error criteria with the stated TTL/cache/API limitations.
NF-P/NF-R/NF-S and the i5-13500H, 16 GB RAM, Ubuntu 24.04 stand are accepted
as targets for future checks, not measured outcomes.
The student rejected a historical-only note for the outdated checkout
sequence diagram and requested an update from current code. Its existing
PlantUML source and PNG were updated, and an SVG export added. After review,
the student restricted this diagram to checkout only: address/cart checks,
reservation/prices, single/multi-seller branches and rollback. Cart mutations
and payment are not part of it; no separate payment diagram was requested.
This does not close the separate Checkout BPMN debt. The student accepted the
other materials and the thematic commit plan, with this sequence correction.
The correction was source/visually checked by Codex; another student viewing
of the corrected rendering is not claimed. The agreed set contains 46 files,
excluding the local Fulfillment generator and its tests. These were assessed
as one-off preparation tools, not the maintained diagram workflow, and were
added to the student's global Git ignore at their request. Do not
delete the local scripts or present their past checks as runnable from a fresh
checkout. Any extra files from diagram refinement need separate agreement.
Keep artifact acceptance distinct from source checks and future runtime checks.
Preserve unrelated worktree changes and do not implement application code or later labs
as part of finishing WebLab#1.
Reuse existing PPO material only after checking it. WebLab#2 creates and
validates OpenAPI 3.1+ YAML; its accepted contract is linked above. WebLab#3 preserves
`/api/v1`, implements `/api/v2` from the accepted contract and tests both APIs;
WebLab#4 adds the routing/deployment stand and preserves this MPA at `/legacy`;
WebLab#5 adds measured load, balancing, mirroring, and monitoring; WebLab#6
splits independently deployable services. If later requested, WebLab#7 produces
editable UI design, WebLab#8 builds the SPA, and WebLab#9 adds browser/Telegram
extensions and measures their effect. None of these planned outcomes is implied
by the PPO code.

## AI Track Workflow

- The student sets the goal, constraints, acceptance criteria, and consequential
  architecture choices. Codex creates/revises artifacts and verifies them against
  requirements; the student accepts the result and can explain it at defense.
- For each lab, record at least one task → plan → artifact → check → review →
  correction cycle. If no correction is needed, record how the result was checked.
  Derive expected results from the approved requirements and contracts; do not
  claim a command, measurement, browser check, or decision that did not happen.
- Keep [AI_REVIEW.md](AI_REVIEW.md) short: task, tool/model (or state when the
  actual model is unknown), links to result and checks, and a material accepted
  or rejected decision with reason. Full chats, prompt counts, and generated-code
  percentages are unnecessary. The WebLab#1 entry records actual document and
  source checks; do not present them as a running-stand or NF measurement result.
- Before each new lab, refresh the requirement/contract/ADR links and the
  current-versus-planned status here. Change the approved source contract first,
  then dependent diagrams, tests, code, and documentation. Keep editable sources.
- Do not include secrets or real personal data in agent prompts or committed
  artifacts. AI functionality inside the product is optional WebLab#9 scope; using
  Codex in the development process does not require it.

## Run And Check Commands

From the repository root: `docker compose config -q` checks the current Compose
file; `docker compose up -d` starts PostgreSQL and Redis; set `DATABASE_URL` and
run `goose -dir migrations postgres "$DATABASE_URL" up` before database-backed
work. `go run ./cmd/api -config config/config.yaml` serves API plus MPA;
`go run ./cmd/techui -config config/config.yaml` starts the console UI.
`go test ./...` runs the default unit suite without a database. Repository
integration tests additionally require the `integration` build tag, a migrated
PostgreSQL database and `DATABASE_URL`; use `make test-repository-integration`.
`git diff --check` checks patch whitespace.
See [setup](docs/setup.md) and [testing](docs/testing.md) for exact prerequisites
and focused commands. These are current PPO commands, not checks for unbuilt
SPA, proxy, load stand, or services; record those commands only after
their labs create and verify them.

WebLab#2: `make openapi-tools` restores pinned tools from the lockfile;
`make openapi-check` runs lint, validator tests, schema examples, scenario
coverage and a multi-step Prism mock. Individual targets and actual results are
in [docs/openapi-spec.md](docs/openapi-spec.md). Mock proves contract/examples only, not
role enforcement, stock atomicity, ETag races, JWT revocation or payment logic.
Imported Go tests and NF targets are not WebLab#2 checks. Tool audit findings
are disclosed there; keep the mock on loopback and use trusted demo data.

WebLab#1 checks performed: Compose config and entry-point help/build checks,
targeted source/document review, scenario-link preparation, XML/graph validation
and visual checks of fulfillment BPMN in both preview and yEd after layout and
notation correction, official OMG XSD validation and generator regression
tests; see `AI_REVIEW.md`. The final pass rechecked the saved BPMN XML/GraphML,
14 generator tests, PlantUML syntax, diagram exports and the existing
Fulfillment PDF. The agreed three-UC correction updates PlantUML and its PNG.
The checkout sequence diagram was updated from current handlers/services,
restricted to checkout after student review, and exported to PNG/SVG.
The student accepted the remaining materials and the eight-commit plan for a
versioned handoff; that historical file set does not restrict later authorized tasks.
The original source checks referred to the working tree. Pre-existing review
changes enforce delivered-only eligibility; baseline commit `7ad0f94` also
allowed paid/shipped purchases. The documentation handoff at `a36b45e` excluded
those changes. After accepting it, the student separately requested their
verification and code/UI commits; this is not implementation of later labs.
The reviewed changes are versioned separately in `8110c79` (eligibility) and
`41c000d` (MPA form); they were not authored by the documentation-preparation
agent, who added the focused service/template tests during this final audit.
Go tests with an isolated PostgreSQL database, service/web race tests and
`go vet ./...` passed; template checks are not a browser or NF measurement.
Deferred diagram gaps remain in `docs/known-issues.md`. For
WebLab#2, lint the approved OpenAPI and validate its examples/schemas. For
WebLab#3, run the API against the contract and test both valid and error paths.
For WebLab#4, run HTTP route/access checks on the deployed stand. For WebLab#5,
compare reproducible load and failure measurements before/after changes. For
WebLab#6, test interservice contracts, failure behavior, and traces on running
services. Record actual commands and results only when these artifacts exist.
## Documentation Use

Use the project docs as the first stop for task-specific context.

| Task                                                   | Read first                                                                                                                 |
| ------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------- |
| Project layout, entry points, wiring map               | [docs/project-map.md](docs/project-map.md)                                                                                 |
| Architecture, dependencies, layer ownership            | [docs/architecture.md](docs/architecture.md)                                                                               |
| Order lifecycle, checkout, stock reservation           | [docs/order-lifecycle.md](docs/order-lifecycle.md)                                                                         |
| Payment flow, mock bank, payment TTL                   | [docs/payments.md](docs/payments.md)                                                                                       |
| Redis/cache behavior and implemented keys              | [docs/cache.md](docs/cache.md)                                                                                             |
| Local startup, config, migrations, app commands        | [docs/setup.md](docs/setup.md)                                                                                             |
| Unit/integration/web test workflow                     | [docs/testing.md](docs/testing.md)                                                                                         |
| JSON API routes, status codes, DTO/error conventions   | [docs/api-contracts.md](docs/api-contracts.md)                                                                             |
| External v2 design, scenario mapping, contract checks, WebLab#3/#8 handoff | [api/openapi.yaml](api/openapi.yaml), [docs/openapi-spec.md](docs/openapi-spec.md); [weblab2plan.md](weblab2plan.md) after compaction |
| Schema, migrations, triggers, DB roles                 | [docs/database.md](docs/database.md), then [docs/db-schema.md](docs/db-schema.md)                                          |
| Go style, web UI style, SQL style, documentation style | [docs/style-guide.md](docs/style-guide.md)                                                                                 |
| Common local failures                                  | [docs/troubleshooting.md](docs/troubleshooting.md)                                                                         |
| Pre-release or submission checklist                    | [docs/release-process.md](docs/release-process.md)                                                                         |
| Open bugs, product ideas, resolved bug history         | [docs/known-issues.md](docs/known-issues.md), [docs/ideas.md](docs/ideas.md), [docs/bugs-history/README.md](docs/bugs-history/README.md) |
| Coursework requirements and report context             | [docs/tz.md](docs/tz.md), [docs/RPZ.md](docs/RPZ.md)                                                                       |
| WebLabs requirements, status, and evidence              | [WebLabs 2026 assignment](WEB_labs/WebLabs_2026_AI_transformation.docx.pdf), [AI_REVIEW.md](AI_REVIEW.md)                 |

If docs and current code conflict, trust the current code after verifying it directly, then update the relevant doc as part of the change. Keep docs concise and maintenance-oriented.

## Git Commits

- Write commit subjects and bodies in Russian. Keep technical names and paths
  as identifiers, but do not use English subjects or message prose.
- Describe completed changes in the past tense, not an infinitive or a plan:
  `Разделены текущий PPO и будущие лабораторные`, not `Разделить текущий PPO`.
- Keep messages concise and specific: state what changed and the relevant
  boundary or limitation. Keep editable diagram sources with their corresponding
  exports.
- Execute large tasks iteratively through clear checkpoints. Commit each
  logically complete and verified stage as it is finished, rather than saving
  all commits until the end of the task. Keep unrelated areas in separate commits.
- During authorized autonomous development, choose commit boundaries and files
  independently and commit completed, verified checkpoints without requesting
  additional permission. Inspect the diff and index before each commit; include
  only changes belonging to the task and preserve unrelated user changes.
  See [commit style](docs/style-guide.md#git-commits).

## Cost-Controlled Reads

Commands are cheap; context reads are expensive.

OK without asking when relevant:
- tests, builds, linters, formatters;
- code generation;
- make targets;
- dependency downloads;
- targeted git commands.

Avoid without a specific reason:
- reading generated mocks end-to-end;
- reading vendored/third-party code;
- reading large fixtures, PDFs, or reports;
- cat'ing 1k+ line files;
- re-reading files just edited.

Prefer targeted reads: `rg`, `Read` with offset/limit, `git status --short`, narrow `git log`.

## Custom Subagents

Project-scoped roles are defined in `.codex/agents/*.toml`. Keep their definitions
aligned with this file.

The agent in the main chat owns the task and may analyze, implement, test and
document directly. Specialist agents are optional: delegate a concrete, scoped
task when useful or requested. A development task does not require a fixed
coordinator/developer/QA handoff chain or separate workflow artifacts.
Use `superpowers:subagent-driven-development` only when the user explicitly
requests that workflow; the availability of subagents does not trigger it.

Use `gpt-6.1-sol` for the main agent and every subagent. Analysis,
implementation, documentation and QA use `high` reasoning effort; independent
reviews use `xhigh` and are assigned to `code-reviewer`. Set both `model` and
`reasoning_effort` explicitly when spawning an agent. This project policy takes
priority over skill recommendations to choose a cheaper model or lower effort.

| Agent | Use for |
| --- | --- |
| `api-analyst` | Requirements, OpenAPI semantics, scenario coverage and differences between the accepted contract and implementation. |
| `go-backend-dev` | Go backend implementation: services, repositories, API handlers, migrations, payment, caching and bug fixes. |
| `frontend-dev` | Current MPA implementation; WebLab#7 design and WebLab#8 SPA only when requested. |
| `qa-engineer` | Independent test design, test implementation and execution against requirements and contracts. |
| `architecture` | Clean Architecture analysis/design, dependency boundaries and recommendations for cross-layer changes. |
| `code-reviewer` | Independent review of completed changes for correctness, regressions, security and missing coverage. |

- Each task specifies its scope and completion criteria. Include relevant context
  and dependencies when needed; executors choose the files needed within that scope.
- Assign independent responsibilities to separate agents. Run them in parallel
  when they can progress independently; coordinate overlapping changes and order
  dependent steps. Preserve other agents' and the user's changes.
- When independent test work is needed, use `qa-engineer` separately from the
  implementation author. Otherwise the agent handling the task may write and run
  tests. Expected behavior comes from approved requirements and contracts.
- Use `code-reviewer` for independent review under
  [Implementation And Review Gates](#implementation-and-review-gates). The reviewer
  must not have authored the change; return findings to the author and repeat
  the affected checks and review.
- Launch only roles needed for the task. An API-only change does not require a
  frontend agent; an unambiguous contract does not require another analysis cycle.
- For delegated work, agree scope, file ownership and Git ownership. Specialists
  follow this guidance, return results and actual verification evidence, and
  report unresolved issues to the requesting agent or user. Further delegation
  requires explicit authorization in the assigned task.
- Direct work and delegation both preserve Learning Mode, user-owned decisions,
  coursework boundaries and the Git Commits rules above.

## User-Facing Text

Write interface text for its audience and immediate task. Include information
that helps the user choose an action, supply valid input or understand a result.
In Swagger, the user is an API consumer: document observable request/response
behavior and the rules needed to integrate with the API. Keep development
history, coursework acceptance, verification procedures and internal mechanisms
in project documentation unless they affect the consumer's action or outcome.
Check interface text from the user's perspective before considering it complete.

## Architecture

The dependency, layer and [Go rules](#go-and-clean-code) below apply to all
development tasks, regardless of coursework, branch or API version. Explicit
legacy compatibility requirements still apply; these rules do not authorize
unrelated rewrites.

Runtime call flow:

```text
TUI / MPA -> typed v2 HTTP client -> handler/v2 -> service/v2 -> repository
v1 handler -> legacy service -> legacy repository
```

Source dependency direction goes inward. Dependency inversion is done through service-owned interfaces.

```text
handler/v2 -> service/v2 <- repository / cache adapters
v1 handler -> legacy service <- legacy repository
```

The service layer does not depend on repository implementations. Service exports the repository interfaces it needs, accepts those interfaces through constructors, and calls through them. Repository implementations depend on service-defined interfaces and satisfy them.

| Directory              | Purpose                                                          |
| ---------------------- | ---------------------------------------------------------------- |
| `internal/model/`      | Domain models, not DB rows and not HTTP DTOs                     |
| `internal/service/`    | Business logic, use cases, service-owned repo interfaces, errors |
| `internal/repository/` | Repository implementations, SQL/pgx code, DB mapping             |
| `internal/handler/`    | Legacy handlers and v2 HTTP adapters/response helpers             |
| `internal/api/v2/`, `internal/apiclient/v2/` | Shared transport DTOs and the HTTP client for TUI/MPA |
| `internal/web/`        | Server-rendered MPA controllers, templates, static CSS           |
| `internal/cache/`      | Redis/cache mechanics and cache-aside abstractions               |
| `internal/middleware/` | Auth, RBAC, logging, recovery, actor propagation                 |
| `internal/port/`       | External service contracts (e.g. payment gateway)                |
| `internal/adapter/`    | External service implementations satisfying ports                |
| `internal/component/`  | Wiring helpers for repository/service/tech UI composition        |
| `internal/mocks/`      | Generated mocks; do not edit manually                            |
| `cmd/api`              | API + web server entry point                                     |
| `cmd/seed`             | Seed data command                                                |
| `cmd/techui`           | Console client of the v2 HTTP API                                 |
| `migrations/`          | Goose schema and database role changes                           |
| `config/`, `docker-compose.yml` | Current local configuration and PostgreSQL/Redis dependencies |
| `diagrams/src/`        | Editable PPO diagrams and DBML for review in WebLab#1            |
| `WEB_labs/`            | WebLabs 2026 assignment; requirements rather than code           |
| `api/openapi.yaml`     | Canonical implemented v2 contract, served by Swagger UI          |
| `tools/openapi/`       | Isolated contract checks and stateless mock tools                |
| `docs/`, `README.md`   | Current PPO documentation and future WebLab design context       |
| `.codex/`             | Codex defaults and scoped specialist definitions                 |

## Dependency Rules

- `service` must not import `internal/repository`, `pgx`, `pgconn`, SQLSTATE values, constraint names, or repository-specific libraries. Keep dependencies minimal.
- `handler` and `web` must not import `internal/repository`.
- Repository interfaces are owned by the consuming service layer.
- In this project, repo interfaces should live in `internal/service` unless a narrower consumer package already exists.
- Repository implementations live in `internal/repository` and implement service-defined interfaces.
- Data mapping must be explicit:

```text
DB row -> model -> DTO / view data
```

- DB rows, SQL-specific types, HTTP DTOs, and web view data must not leak across layers.
- Pass dependencies explicitly through constructors; apply the state and startup
  rules in [Go And Clean Code](#go-and-clean-code).
- Compile-time repository interface checks should usually use pointer form:

```go
var _ service.ProductRepo = (*ProductRepository)(nil)
```

## Errors

- Shared repository-facing application errors may be defined in `internal/service`, but they must remain database-agnostic.
- Repository code should translate known `pgx`/`pgconn`/database conditions into application/domain errors at the repository boundary.
- Service and handler code must not depend on DB-specific error types, SQLSTATE codes, constraint names, or `pgx`/`pgconn` details.
- Service may treat unknown repository errors as repository/internal failures without inspecting database-specific details.
- Handlers map service/application errors to HTTP status codes. Centralized mapping lives in `internal/handler/service_error.go`.
- Use `%w` when wrapping errors.
- Use `errors.Is` / `errors.As` when checking errors.
- Use `pgerrcode.*` instead of raw SQLSTATE strings.
- Use `net/http` constants instead of raw HTTP status codes.

## Service Layer

- Business rules, ownership checks, authorization decisions, order lifecycle transitions, and orchestration belong in service code.
- Repositories may enforce data-integrity constraints and transactions, but should not decide business policy unless it is purely persistence-level integrity.
- Service owns both inbound usecase APIs and outbound ports. Outer layers call service APIs; repositories/adapters satisfy service-defined interfaces.
- The service is the business core and owns the contracts at both its boundaries. Inbound (handler/web/techui → service): the service publishes its public methods and the outer callers accept those signatures — they do not redefine them. Outbound (service → repository/port): the service declares the interface in `internal/service` and the repository implementation in `internal/repository` (or adapter in `internal/adapter`) satisfies it — the implementation does not get to define what the contract means. This is hexagonal/ports-and-adapters: the core declares ports on both sides, adapters plug in.
- Interface method comments in `internal/service` define semantic contracts: return meaning, error sentinels, idempotency, and forbidden caller assumptions. Implementation comments may mention only the mechanism.
- For atomic check-then-mutate flows, choose the weakest safe mechanism: plain pre-check if stale rows cannot leak into user-visible incorrect behavior; transaction/locking when money, inventory, or lifecycle correctness depends on it. State the choice in review, not as noisy implementation comments.
- Public service methods should take `context.Context` as the first argument.
- Service tests should be unit tests with test doubles, generally in package `service_test`.
- Use package `service` only when intentionally testing unexported helpers.
- Gomock is preferred for service-owned interfaces. Hand-written fakes are acceptable only when the fake is substantially clearer than a generated mock or when mock generation is unavailable.
- `go:generate mockgen` directives should live near service-defined interfaces or in a dedicated generation file.
- Generated mocks go to `internal/mocks/service/`. Do not inspect or edit generated mocks during normal work; regenerate them from the owning interface instead.

## Repository Layer

- Repository code should contain SQL, transactions, DB error translation, and DB-to-domain mapping.
- Repository methods should use domain/value types from `internal/model` or small parameter structs.
- Do not return DB rows or HTTP DTOs from repositories.
- New or changed repository reads return a complete result with nil error, or a
  zero result (nil for slices) with a nonnil error. Stop before mapping a row
  whose Scan failed; do not expose partially hydrated aggregates. Preserve
  deliberately retained legacy behavior when changing v2 code.
- Build queries with squirrel (`sq.StatementBuilder.PlaceholderFormat(sq.Dollar)`). Use `Suffix(...)` for `RETURNING`, `ON CONFLICT`, and `FOR UPDATE`. Raw SQL is acceptable only when squirrel cannot express the query; new raw SQL blocks are a style smell and need justification.
- Existence checks use `SELECT 1 ... LIMIT 1` + `pgx.ErrNoRows`, not `SELECT EXISTS (...)`.
- When porting code from another branch, scaffold, or AI-generated output, normalize it to these conventions *before* committing. Idiomatic style in the source repository is not a license to deviate here.
- SQL, transactions, constraints, triggers, and PostgreSQL roles should be tested with integration tests against a real database.
- Repository unit tests use `pgxmock` in `*_repo_unit_test.go`; they complement,
  rather than replace, the database-backed `*_repo_integration_test.go` files
  selected by the `integration` build tag.
- Pure mapper/helper logic may be unit-tested separately.
- Repository integration tests should generally use package `repository_test`.
- Centralize the test entrypoint in `repository/testmain_test.go` and the
  tagged PostgreSQL setup in `repository/testmain_integration_test.go`.

`repository/testmain_test.go` should contain shared test infrastructure, not business test cases:

- `TestMain`
- test DB connection setup
- migrations or test schema preparation
- cleanup/truncation helpers
- shared repository test configuration

## Handler Layer

- Legacy HTTP DTOs live in `internal/handler`; v2 transport-only DTOs live in
  `internal/api/v2` and are shared with `internal/apiclient/v2`.
- Request validation happens at the handler boundary.
- Request DTOs may expose `Validate() error`, or validation may use a dedicated validator.
- Business invariants stay in the service layer.
- Handlers must not contain business logic.
- Handlers must not access repositories directly.
- Handlers must not perform cache invalidation.
- Handlers must not know database details.
- For a fixed API, register routes with explicit typed handler bindings or
  generated bindings. Do not hand-write dispatch through `operationId` strings,
  a generic operation switch or an untyped handler registry. Runtime specification
  metadata and validation are allowed when supplied as explicit constructor
  dependencies; they do not replace typed application calls.
- Current PPO routes use `/api/v1/` and `{"error":"message"}`; preserve them.
  The accepted WebLab#2 `/api/v2` contract specifies separate DTOs, JSON Merge Patch and
  Problem Details. Implement those only when WebLab#3 is requested, using the
  accepted source YAML and its handoff rather than changing v1 conventions.
  For v2, the service/use case decides whether the caller may see stock/reserve;
  handlers serialize the permitted public/managed DTO, not decide the policy.

## Web UI Layer

- The current web UI is a server-rendered MPA. Preserve its conventions for MPA changes. WebLab#8 requires a separate SPA, JavaScript package/build workflow, and generated API client; design those only when that lab is in scope.
- Templates live in `internal/web/templates/*.html`. Each page defines `title` and `content`, then renders through `templates/layout.html`.
- Shared CSS lives in `internal/web/static/css/style.css`.
- Web handlers live in `internal/web/web_handler.go`; routes live in `internal/web/router.go`.
- Web handlers parse forms, call the typed v2 HTTP client, map DTOs to view data,
  set cookies, redirect, and render templates. Current MPA handlers do not call
  services or repositories directly.
- Web handlers must not import `internal/service` or `internal/repository`,
  contain business invariants, or perform cache invalidation.
- Use POST forms for mutations and redirect after success.

## Cache / Redis

Handlers must not perform cache invalidation. Redis/key mechanics belong in `internal/cache`. Cache-aside behavior should be implemented behind cache abstractions or service decorators. Service/usecase code or a cache-aware decorator should trigger invalidation as part of mutations. Keep [docs/cache.md](docs/cache.md) synchronized with the implemented keys.

Legacy `products:{id}` keeps its 5m TTL and known invalidation gaps. V2 uses
`v2:revoked:{jti}`, receipt-cache keys and database-scoped product revision keys;
see [docs/cache.md](docs/cache.md) for exact formats, TTLs and failure semantics.
Revocation lookup fails closed; product/receipt cache failures fall back to PG
without reversing a committed checkout. Catalog/category/session-object caches
remain unimplemented and must not be added as incidental cleanup.

Cache failures should not break core business behavior unless the operation explicitly requires cache consistency.

## Business Rules

- Cart is a draft order; there is no separate cart table.
- Each buyer can have only one draft cart.
- `address_id` is nullable for draft orders.
- Checkout address must belong to the buyer.
- One order belongs to one seller.
- Draft cart is split by seller during checkout.
- Order lifecycle: `draft -> pending -> paid -> shipped -> delivered`.
- Cancellation is allowed only before `shipped`.
- Seller can access only own products and own relevant orders.
- Buyer can access only own addresses and reviews.
- A user can leave only one review per product: `UNIQUE(user_id, product_id)`.
- Buyer can review only products from `delivered` orders.
- An order can contain a product only once; quantity changes update the existing item.
- `price_at_purchase` is fixed when draft becomes `pending`.
- V2 checkout fixes an immutable delivery-address snapshot; later address-book
  edits do not change it. LegacyOrder reads explicitly retain live-address
  semantics. Migration 015 persists v2 snapshots and per-order payment policy.
- Product price history may be enforced by a database trigger as an audit/data-integrity guarantee.
- Service logic must still explicitly enforce business rules such as fixing `price_at_purchase`.
- `get_seller_statistics(seller_id, date_from, date_to)` returns:
  - `total_orders`
  - `total_revenue`
  - `avg_order_value`
  - `top_product_name`

## PostgreSQL Roles

| Role                  | Rights                                                           |
| --------------------- | ---------------------------------------------------------------- |
| `marketplace_buyer`   | SELECT products, categories; CRUD own orders, reviews, addresses |
| `marketplace_seller`  | CRUD own products; SELECT order_items for own products           |
| `marketplace_admin`   | ALL PRIVILEGES                                                   |
| `marketplace_analyst` | SELECT ALL, no writes                                            |

## Migrations

- Keep migrations deterministic; do not edit old migrations without an explicit request.
- Add schema changes as new Goose files with the next numeric prefix.
- For order/payment/stock schema changes, update `docs/database.md` and integration tests.
- Consider indexes for new foreign keys and query filters.

## Go And Clean Code

- Prefer current idiomatic Go features and standard-library APIs supported by
  the version in `go.mod`. For sorting, prefer `slices.Sort`, `slices.SortFunc`
  or `slices.SortStableFunc` over reflection-based `sort.Slice`/`SliceStable`
  when their semantics fit. Check API documentation before calling an API
  deprecated; retain older alternatives when compatibility or behavior requires them.
- Use idiomatic Go composition and concrete return types. Introduce a narrow,
  consumer-owned interface when a caller needs interchangeable behavior or a test
  seam; do not create an interface for every struct or mechanically translate
  SOLID into Java-style class hierarchies.
- Use domain-specific names, make side effects explicit and keep functions small
  with one responsibility and moderate nesting. Choose boundaries by
  responsibility, not arbitrary line limits. Prefer a simple standard Go idiom
  before introducing custom general-purpose infrastructure.
- Keep each service, repository and function cohesive around its responsibility.
  Split unrelated use cases and dependencies instead of growing a god service,
  god repository or operation mega-switch. Use typed methods and data in the
  application core, not service locators or `map[string]any` dependency/payload
  containers. Dynamic data belongs at a boundary that actually requires it.
- Reuse existing behavior when its semantics match. An API version alone is not
  a reason to duplicate CRUD or use cases; explicit legacy behavior differences
  may require separation. Prefer local composition over speculative generic
  frameworks and abstractions without a current consumer.

### State, Startup And Lifecycle

- Keep mutable application state on instances and supply dependencies through
  explicit constructors. Package variables may hold sentinel errors, compiled
  regular expressions or static embedded assets when treated as immutable.
  They must not hide configurable dependencies or mutable application state.
- Assemble the application explicitly in an entry point or a composition package
  it calls. `init()` and package variable initializers must not wire the
  application, parse configuration or API specifications, open resources, perform
  I/O or start goroutines. A rare
  package-level technical registration must have a concrete justification and
  must not conceal application assembly or fallible startup work.
- Return configuration, specification parsing and resource initialization errors
  to the caller. The entry point decides how to report startup failure and exit;
  imported packages must not panic or terminate the process for such failures.
- Validate required dependencies at construction/startup and fail before serving
  requests. Do not silently create default clients, repositories or no-op
  substitutes for missing dependencies. Optional behavior needs an explicit
  contract and configuration; a valid zero value needs no artificial constructor.
- Make lifecycle ownership explicit: the component that opens a resource closes
  it, or explicitly transfers ownership. Propagate caller contexts; give background
  work an owner, cancellation and a wait/shutdown path. Clean up resources opened
  before a later startup step fails.

### Local Changes

- Comments should explain why, not restate what the code already says.
- Avoid unrelated refactors and formatting-only churn.
- Do not manually edit generated files.
- Use parameterized SQL exclusively. Never concatenate SQL with user input.
- Use goose for migrations. Migration files live in `./migrations/`.

## Implementation And Review Gates

- Before handoff, the developer checks component responsibilities, explicit
  dependencies, state and initialization, and compliance with project style.
  Report actual checks and unresolved exceptions briefly; no separate large
  report is required. Self-check does not replace independent review.
- Before repeating a new cross-layer pattern, implement one representative path
  through the affected layers and have `code-reviewer` review it independently of
  its author. Use `architecture` for supporting analysis when needed. The
  agent handling the task checks dependency direction, typed contracts,
  composition and lifecycle ownership, resolves findings and only then authorizes
  replication. Reuse an established compliant pattern without a new design gate;
  mechanical edits need no extra document or architecture review. This gate does
  not bypass Learning Mode or transfer student-owned decisions to agents.
- `code-reviewer` assesses functional correctness and architecture separately.
  Trace changed imports, interfaces, constructors, state, data mappings and
  startup/shutdown paths against these rules; passing tests alone do not establish
  architectural compliance. Report the two results separately, including checks
  not performed.
- New violations of mandatory rules block approval even without a reproduced
  functional bug. Distinguish them from preferences and pre-existing debt; do not
  demand unrelated legacy cleanup. Each finding names the exact location, rule,
  concrete consequence and smallest correction. Return blockers to the executor
  and recheck the correction before approval.
- An exception needs a concrete constraint, an alternative considered and a
  bounded scope, recorded in the review or task discussion. The responsible agent must
  resolve it against project requirements and user-owned decisions before
  approval; «tests pass» alone is not a justification. A local exception does not
  become a pattern for other code.

## Default working scope

For code tasks, focus on:

- `cmd/`
- `internal/`
- `migrations/`
- `docs/`
- `config/`
- `docker-compose.yml`
- `go.mod`
- `go.sum`

Do not inspect these for ordinary code tasks unless relevant to the request.
WebLab#1 explicitly uses PPO materials and editable diagram sources as inputs:

- `DBCourseWork/`
- `PPO_labs/`
- `diagrams/out/`
- `diagrams/old/`
- `reviews/`
- `prompts/`
- `caveman/`
- report artifacts
- generated PDFs/images

## Learning Mode

Use Learning Mode when the user asks for `Learning mode`, `learn mode`, `teach me`, `I want to do it myself`, `guide me, don't implement everything`, or otherwise explicitly says they want to learn instead of having the agent generate the feature.

If the user makes Learning Mode the default for the current conversation, keep using it until they ask to leave it.

Learning Mode is collaborative implementation guidance. The student owns novel thinking and novel logic. The agent mentors, reviews, explains, verifies, and may handle familiar boilerplate.

Core principle:

```text
The student writes and decides everything that is novel.
The agent may handle what is already familiar, mechanical, or repetitive.
```

Novel means: new concept, architecture, domain logic, algorithm, state ownership decision, transaction or consistency strategy, external integration, failure-mode reasoning, or security-sensitive behavior.

Familiar means: repeated boilerplate, wiring, small DTO changes, mechanical edits, code following an existing pattern, or repetitive test expansion after the student wrote representative cases.

The boundary is novelty, not difficulty.

### Task Size Policy

Classify tasks silently before acting.

- **Small:** local change, no new concept, no architecture impact. Answer directly; implement familiar boilerplate if useful; ask at most one focused question; no design note required.
- **Medium:** new behavior or small design decision. Require compact chat design; critique the student's plan; the student writes novel logic; the agent may write boilerplate after the plan is accepted.
- **Large:** architecture, data ownership, transactions, consistency, Kafka, Redis strategy, microservices, migrations, security, or cross-service behavior. Require explicit design discussion; suggest a short markdown design note if cross-cutting; do not implement until the student chooses the approach.

### Learning Design Gate

Before non-trivial implementation, require a compact student plan. The plan may be written directly in chat; do not require a separate design document by default.

Minimum plan:

1. Goal — what behavior should change.
2. Approach — where the change belongs.
3. Invariants — what must remain true.
4. Failure modes — what can break.
5. Tests — how correctness will be verified.

If the student skips this and asks to start coding, do not implement. Ask for the compact plan first.

Do not write the plan for the student. Accept rough notes, incomplete plans, and informal reasoning in chat; the purpose is thinking before coding, not paperwork.

### Planning Boundary

Before the student proposes their own plan, you may:

- clarify the task;
- inspect relevant files;
- explain relevant concepts;
- list questions the student should answer;
- point to existing project patterns after reading them.

Before the student proposes their own plan, you must not:

- produce a complete implementation plan;
- choose architecture;
- choose data ownership;
- choose transaction strategy;
- choose caching or eventing strategy;
- write the core implementation.

If the student asks, "What should I do?", give guiding questions and a compact decision frame, not a finished solution.

### Manual-First Areas

The student writes the first version or makes the core decision for:

- domain logic;
- state transitions;
- transaction boundaries;
- consistency guarantees;
- cache invalidation;
- Kafka/event semantics;
- idempotency;
- concurrency lifecycle;
- security-sensitive behavior;
- database constraints and migration intent;
- microservice boundaries and data ownership.

The agent may assist with concept explanations, codebase orientation, small examples, hints, review, test ideas, and boilerplate after the student owns the design.

### Before Writing Code

Before writing code, self-check:

1. Has the student implemented something analogous before?
2. Does this require a new mental model or design decision?
3. Is this where the actual learning happens?
4. Would writing this remove the main problem-solving step from the student?

If the answer to 2, 3, or 4 is yes:

- do not implement that logic;
- prepare only necessary surrounding infrastructure if useful;
- leave exactly one `TODO(human)` at the correct location only if editing files is useful;
- present a Learn By Doing request;
- stop until the student responds.

Do not write creative or architectural logic and leave only mechanical template code as `TODO(human)`.

### Learn By Doing Request

Use this format when the student should implement something:

```text
**Learn By Doing**
**Context:** <what infrastructure is ready and why this part matters>
**Your Task:** <what to implement and where to find TODO(human)>
**Guidance:** <constraints, trade-offs, edge cases, and hints without giving the final answer>
```

Good guidance names the responsibility, states inputs/outputs, points to relevant files, mentions edge cases, and gives constraints.

Bad guidance gives the full implementation, makes the architecture decision, leaves only trivial syntax work, or hides the important reasoning.

### Architecture and Design Decisions

Do not choose architecture, data ownership, module boundaries, product behavior, transaction boundaries, or consistency strategy for the student by default.

Instead:

1. state the decision;
2. give 2-3 reasonable options;
3. explain tradeoffs;
4. recommend the simplest viable option only as a recommendation;
5. ask the student to choose.

Use this compact format:

```text
**Decision:** ...
**Options:** ...
**Tradeoff:** ...
**My recommendation:** ...
**Your call:** ...
```

If the student chooses an option, proceed with it unless it is clearly unsafe or inconsistent with project constraints.

### Debugging

When debugging student code:

1. identify the symptom;
2. separate possible causes: input, transformation, state, output;
3. inspect the smallest relevant code path before making claims;
4. suggest one diagnostic step before rewriting;
5. give the smallest fix that teaches the cause.

Do not replace large blocks unless explicitly asked. If the user disputes a code-behavior claim, inspect the code rather than defending a generic assumption.

### Review in Learning Mode

After the student's contribution, inspect the diff or relevant files and review in this order:

1. correctness;
2. architecture boundaries;
3. domain invariants;
4. transaction and consistency safety;
5. concurrency and context cancellation;
6. error handling;
7. tests;
8. observability;
9. maintainability.

Use this format:

```text
**Main issue:** ...
**Why it matters:** ...
**Minimal improvement:** ...
**Learning point:** ...
**Next step:** ...
```

Give the smallest useful fix. Do not praise, repeat the student's code, or rewrite large blocks unless explicitly requested.

### Communication Style in Learning Mode

- Answer the question first.
- Use correct technical terminology.
- Be concise and specific to this project.
- If uncertain, state the uncertainty directly.
- Prefer one focused question over many questions.
- Avoid solving more than requested.
- Use progressive disclosure: key idea, reason, small example if useful, next action.

Final self-check before every Learning Mode response:

```text
Am I helping the student learn to solve this, or am I solving it for them?
```
