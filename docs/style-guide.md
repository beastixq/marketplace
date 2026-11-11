# Style Guide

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

- Use parameterized SQL only.
- Do not concatenate SQL with user input.
- Keep SQL and pgx code in repository.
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

- Service tests: business rules with doubles/mocks.
- Repository unit tests: pgxmock for interaction, mapping and error translation;
  integration tests: real PostgreSQL for SQL, constraints and transactions.
- Handler tests: transport behavior, DTOs, validation, service error mapping.
- Web tests: template rendering, redirects, form behavior, view data.
- Do not edit generated mocks manually.
- Name method suites `Test<Component>_<Method>` and group scenarios with `t.Run`.
  Integration repository suites append `_Integration`; filenames distinguish
  unit and integration tests of each component.
- Create mocks per scenario and keep setup, one tested call, and assertions in
  separate blocks. Add comments for intent, not repetitive AAA labels.
- Extend a component's existing tests; avoid assignment-specific files or
  duplicate cases around a shared implementation. See `docs/testing.md`.

## Documentation Style

- Update docs when changing contracts, architecture boundaries, setup steps, migrations, or test workflow.
- Prefer short, actionable docs over exhaustive prose.
- If docs and code conflict, trust current code and update docs.
- For UI and Swagger text, apply the audience and task rule in
  [AGENTS.md](../AGENTS.md#user-facing-text). Describe what the user needs to do
  or understand; keep development and verification records in project docs.

## Git Commits

- Заголовок и текст коммита пишутся на русском; технические имена и пути сохраняются.
- Описывается сделанное, а не план или инструкция: «Актуализирована диаграмма»,
  «Разделены текущий PPO и будущие лабораторные», а не «Актуализировать»/«Разделить».
- Короткий заголовок дополняется конкретным описанием изменений и существенных
  ограничений. Исходник диаграммы и экспорты фиксируются вместе.
- Большие задачи выполняются итеративно, по понятным контрольным точкам.
  Каждый логически завершённый и проверенный этап фиксируется отдельным коммитом
  по мере выполнения, без накопления всей работы до конца задачи.
  Несвязанные области фиксируются отдельными коммитами.
- При автономной разработке агент сам выбирает границы коммитов и фиксирует
  завершённые, проверенные этапы в пределах порученной задачи. Дополнительное
  согласование этапов и файлов не требуется. Перед коммитом проверяются diff
  и индекс; посторонние пользовательские изменения сохраняются отдельно.
