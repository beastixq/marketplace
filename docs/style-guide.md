# Style Guide

## Go

- Before changing Go code, apply the mandatory
  [Go And Clean Code rules](agent-development.md#go-and-clean-code), including state,
  startup and lifecycle ownership.
- Follow standard Go formatting with `gofmt`.
- Pass `context.Context` as the first argument on service and repository methods.

## Architecture Style

- Before changing layer contracts or composition, apply the mandatory
  [Architecture and layer rules](agent-development.md#architecture).
- For a new cross-layer pattern and for final review, follow
  [Implementation And Review Gates](agent-development.md#implementation-and-review-gates).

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

- Before changing routes, DTOs, validation or error responses, apply the mandatory
  [Handler Layer rules](agent-development.md#handler-layer) and the contract for the API
  version being changed. They define typed bindings, transport boundaries and
  historical data compatibility.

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
  [AGENTS.md](agent-development.md#user-facing-text). Describe what the user needs to do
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
