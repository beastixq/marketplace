# Style Guide


## General Code Quality

These rules apply to all production code, tests, scripts, CLI tools,
test infrastructure, and CI automation, regardless of language.

### Structure and Responsibilities

- Each function should have one clear responsibility and operate at
  a consistent level of abstraction.
- Do not accumulate unrelated workflows in a single function.
  Separate substantial stages into cohesive, meaningfully named functions.
- Entry points should primarily orchestrate operations rather than
  contain their detailed implementation.
- Prefer straightforward control flow, early returns, and descriptive names.
- Avoid deeply nested conditionals when simpler control flow is possible.
- Avoid mixing orchestration, business logic, subprocess management,
  file I/O, parsing, and reporting in one function.
- Extract functions when doing so improves readability, testability,
  reuse, or separation of responsibilities. Do not introduce
  trivial wrappers that merely rename a single operation.

### Maintainability

- Write code for future maintainers, not just for immediate execution.
- Prefer explicit, idiomatic code over clever or compressed expressions.
- Do not sacrifice readability to minimize the number of changed lines.
- Avoid unexplained magic values, duplicate logic, hidden side effects,
  and unnecessary mutable state.
- Use meaningful constants or configuration for values that define
  operational behavior or are expected to change.
- Reuse existing project conventions and utilities when appropriate,
  but do not reproduce demonstrably poor patterns in new code.
- Avoid unnecessary abstractions, speculative extensibility,
  compatibility layers, and defensive mechanisms without a concrete need.
- Comments should explain non-obvious intent and constraints,
  not narrate self-explanatory code.

### Resource and Error Management

- Make ownership and lifetime of resources explicit.
- Close files, connections, subprocesses, and other resources reliably.
  Prefer language-native scoped resource management.
- Handle subprocess startup, readiness, exit status, and timeout
  separately when those distinctions affect correctness.
- Preserve the original failure when cleanup also fails.
  Report secondary cleanup failures without masking the primary cause.
- Avoid arbitrary sleeps as a substitute for readiness checks
  when a reliable readiness mechanism exists.
- Catch exceptions only when meaningful recovery, translation,
  or cleanup is required. Never silently suppress unexpected failures.

### Changes and Review

- Before modifying code, inspect the surrounding implementation
  and relevant project conventions.
- Prefer focused changes, but not at the expense of code quality.
- If a small feature would worsen an already overloaded function,
  perform the smallest justified structural improvement within scope.
  Request approval when that improvement expands the agreed scope.
- Do not use passing tests as the sole criterion of code quality.
- Review the final diff for readability, responsibility boundaries,
  duplication, error handling, and resource management.
- Do not leave temporary shortcuts or known maintainability defects
  in newly introduced code merely because the tests pass.

## Python

- Follow PEP 8 and established Python idioms.
- Keep imports at module scope unless there is a concrete technical
  reason for a local import, such as a circular dependency,
  optional dependency, or deliberately deferred initialization.
- Group imports into standard library, third-party, and local imports.
- Use `pathlib.Path` for filesystem paths where appropriate.
- Prefer `with` and context managers for deterministic resource cleanup.
- Use `subprocess.run` for simple synchronous commands.
  Use `subprocess.Popen` when lifecycle control or streaming is needed.
- Do not introduce broad exception handlers that obscure failures.
- Keep CLI argument parsing, workflow orchestration, and implementation
  details separate when their complexity warrants it.
- Avoid dense one-line expressions with multiple side effects.
- Add type annotations where they materially improve clarity,
  interfaces, or static analysis.
- Follow configured formatters and linters instead of manually
  inventing formatting conventions.

## Go

- Follow standard Go formatting with `gofmt`.
- Keep functions focused and small enough to read without hidden side effects.
- Prefer clear concrete types until an interface is needed for behavior or testing.
- Accept interfaces where behavior is consumed, not where implemented.
- Pass `context.Context` as the first argument on service and repository methods.
- Prefer constructor injection over package-level mutable state.
- Comments should explain why, not restate what the code says.

## Architecture Style

- Do not describe `handler -> service -> repository` as source dependency direction. That is runtime flow.
- Source dependencies are `handler/web/techui -> service <- repository implementation`.
- Service owns repository interfaces.
- Repository implements service-owned interfaces.
- Handlers and web controllers do not import repositories.
- DB rows, domain models, DTOs, and view data are separate concepts.

## Error Style

- Wrap errors with `%w`.
- Check errors with `errors.Is` and `errors.As`.
- Define database-agnostic application errors in service when shared across layers.
- Translate database-specific errors inside repository code.
- Use `pgerrcode.*` instead of raw SQLSTATE strings.
- Use `net/http` constants instead of raw status codes.

## SQL Style

The query-building conventions below apply to application repository code.
For layer boundaries and the scope of migration and cleanup scripts, see
[Dependency Rules](architecture.md#dependency-rules).

- Use parameterized SQL only.
- Do not concatenate SQL with user input.
- Build queries with squirrel (`sq.StatementBuilder.PlaceholderFormat(sq.Dollar)`). Reach for raw `const sql = "..."` strings only when a query genuinely cannot be expressed through the builder (rare — CTEs and dialect-specific clauses are the typical exceptions). `Suffix(...)` is the idiomatic way to attach `RETURNING ...`, `ON CONFLICT ...`, and `FOR UPDATE` to a squirrel-built query.
- Existence checks use `SELECT 1 ... LIMIT 1` and treat `pgx.ErrNoRows` as "absent". Do not use `SELECT EXISTS (...)` unless there is a concrete reason squirrel cannot express the underlying query.
- Keep transactions explicit.
- Keep mapper logic explicit; avoid magic struct scanning when a local explicit mapper is clearer.
- When importing code from another branch, scaffold, or AI-generated output into this repository, normalize it to the conventions above *before* committing. Raw SQL strings that are idiomatic in the source repository are a layer-style smell here.

## API Style

- Routes live under `/api/v1`.
- Request validation happens in handlers.
- Business validation happens in service.
- Response DTOs live in `internal/handler`.
- Error responses use `{"error":"message"}`.
- Keep service error mapping centralized in `internal/handler/service_error.go`.

## Web UI Style

- The current web UI is a server-rendered MPA. WebLab#8 requires a separate SPA
  later; apply these template rules to the existing MPA, not that future client.
- Templates live in `internal/web/templates`.
- Shared CSS lives in `internal/web/static/css/style.css`.
- Pages should define `title` and `content` templates and render through `layout.html`.
- Keep templates mostly presentational. Move complex view shaping into `web_handler.go`.
- Keep business rules in service, not templates or web handlers.
- Use POST forms for mutations and redirect after success.
- Match the current restrained UI: simple surfaces, light borders, blue primary actions, compact tables/lists/forms.

## Testing Style

- Service unit tests: business rules with doubles/mocks. Tagged external
  `service_test` integration suites use real repositories, transactions and PostgreSQL.
- Repository unit tests: pgxmock for interaction, mapping and error translation;
  integration tests: real PostgreSQL for SQL, constraints and transactions.
- Handler tests: transport behavior, DTOs, validation, service error mapping.
- Web tests: template rendering, redirects, form behavior, view data.
- Do not edit generated mocks manually.
- Name method suites `Test<Component>_<Method>` and group scenarios with `t.Run`.
  Integration service/repository suites append `_Integration`; filenames distinguish
  unit and integration tests of each component.
- Create mocks per scenario and keep setup, one tested call, and assertions in
  separate blocks. Add comments for intent, not repetitive AAA labels.
- Extend a component's existing tests; avoid assignment-specific files or
  duplicate cases around a shared implementation. See `docs/testing.md`.

## Documentation Style

- Update docs when changing contracts, architecture boundaries, setup steps, migrations, or test workflow.
- Prefer short, actionable docs over exhaustive prose.
- Code establishes implemented behavior; agreed requirements and contracts
  establish expected behavior. When they conflict, verify whether the code is
  defective or the documentation is outdated. Do not redefine expected behavior
  to match the implementation without agreement.

## Git Commits

- Заголовок и текст коммита пишутся на русском; технические имена и пути сохраняются.
- Описывается сделанное, а не план или инструкция: «Актуализирована диаграмма»,
  «Разделены текущий PPO и будущие лабораторные», а не «Актуализировать»/«Разделить».
- Короткий заголовок дополняется конкретным описанием изменений и существенных
  ограничений. Несвязанные области разделяются; исходник диаграммы и экспорты
  фиксируются вместе.
- Агент самостоятельно определяет состав коммита в рамках согласованной задачи,
  без дополнительного согласования списка файлов. Перед коммитом проверяет staged
  diff и включает только относящиеся к задаче изменения; посторонние изменения
  остаются нетронутыми.
