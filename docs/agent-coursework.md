# Контекст курсов и история решений

**Исторический контекст:** записанные ниже состояния веток относятся к прежним
лабораторным. После WebLab#3 API v1 удалена; текущая архитектура и правила
находятся в корневом AGENTS.md, project-map.md и agent-development.md.


Читайте этот документ при работе над WebLabs, отчётами и диаграммами, при проверке
исторических согласований или смене учебного трека. Это перенесённый контекст,
а не свидетельство нового запуска приложения или тестов. Текущее состояние ЛР2
и ручной обход находятся в [testing.md](testing.md) и
[проверочном сценарии](testing-lab2-checklist.md).
Пути и команды в исторических записях указаны относительно корня репозитория.

## WebLab#5

Ветка `lab5` была продвинута fast-forward от завершённой `lab4`
(`9d7ecdf`); историческая версия ППО сохранена в `backup/ppo-lab5`.
Студент выбрал ИИ-трек и итеративное согласование решений.
[План эксперимента](weblab5-experiment.md) утверждён до запусков:
JSON API v2, NF-P, чтение и запись, сравнение результатов при одинаковых
условиях и переиспользование нагрузки TAD-Lab4. Ресурсный подход:
привязка CPU и 1 ГиБ памяти на контейнер. Выборочно перенесён общий пакет
[нагрузки TAD и WebLab](../tests/loadtest/README.md); сохранять оба сценария,
интегрировать в `main` только после завершения ЛР. Утверждены роли и маршрутизация трёх экземпляров
([балансировка](routing.md#weblab5-балансировка-чтения)); функционально
проверены 20/10/10 из 40 GET, запись только на основном и права SELECT.
Асинхронная физическая репликация также согласована и функционально
проверена ([настройка PostgreSQL](database.md#физическая-репликация-weblab5)).
Зеркало из трёх отдельных экземпляров согласовано и проверено: 2:1:1,
запись на primary, чтения с primary/standby, префиксы и оплата
([маршрутизация](routing.md#weblab5-отдельное-зеркало)).
Заголовок Server заменён на Marketplace через штатный njs, проверены
основные и зеркальные маршруты. Студент согласовал HTTP-кэширование
публичной статики на один час и gzip; оба режима функционально проверены.
Наблюдаемость согласована и реализована: общие cAdvisor/Prometheus
для TAD и WebLab, Grafana под /monitoring, Loki и Alloy; проверены данные
со всех шести экземпляров. См. [наблюдаемость](monitoring.md).
Ресурсный бюджет, три нагрузочных сценария и максимум 5 минут на прогон
согласованы. Общий раннер расширен, четыре пятисекундных функциональных
прогона прошли на rootless Docker; rootful smoke подтвердил фактические
CPU, RAM-лимиты и метрики I/O PostgreSQL. Допуск хоста согласован,
первая пара пятиминутных измерений чтения завершена:
[отчёт](loadtest-report.md). PostgreSQL не достигла насыщения, k6
почти полностью занял выделенное ядро. Упрощение измерительного GET
и CPU 0/2 для k6 согласованы и проверены. В повторной паре чтения
1904,85 → 2828,15 RPS; PostgreSQL насыщается в balanced. Согласованное
улучшение DB CPU 9,11 дало 3675,97 RPS; mixed с ним — 3136,87 HTTP RPS,
все 31 959 мутаций на writer, ноль HTTP-ошибок. Проверка отказа выявила
долгое подключение к upstream; студент согласовал тайм-аут 1 с. Повтор
подтвердил чтение через reader, отказ записи и восстановление writer.
Естественное отставание standby показано через 404 → 200 без паузы WAL.
Сценарии, результаты и графики: [отчёт](loadtest-report.md).
Обязательные этапы выполнены. 11.12.2026 студент согласовал завершение работы
в `lab5` и интеграцию в `main` с сохранением обоих наборов нагрузочных
сценариев. Самостоятельная сверка исходных материалов и сдача остаются за
студентом; тестовые проекты по-прежнему изолировать.
Ход работы и проверки фиксируются в [AI_REVIEW](../AI_REVIEW.md#weblab5--план-эксперимента-2026-12-02).

## WebLab#4

Студент согласовал [таблицу маршрутов](routing.md) по
[заданию, стр. 9–10](../WEB_labs/WebLabs_2026_AI_transformation.docx.pdf#page=9).
Основа — [OpenAPI v2](../api/openapi.yaml) и текущий Go MPA. API и Swagger уже
проверены через NGINX на изолированном стенде с [Compose-файлом дополнений](../docker-compose.proxy.yml).
MPA под `/legacy/` проверен вместе с оплатой. `/` и `/reserved/` отдают одну
приветственную страницу, `/documentation` визуализирует README, исходник доступен
на `/documentation/raw`. Добавлены
`/status`, `/health` и `/ready`. Под `/admin/` доступен pgAdmin с обязательным
входом и заранее зарегистрированным сервером Marketplace. Страница
`/management` собрала ссылки на восемь маршрутов из задания. Запуск описан в
[README](../README.md#запуск-с-nginx), решения и проверки — в [AI_REVIEW](../AI_REVIEW.md).
Единый HTTP-прогон запускается командой `make test-proxy-routes`. Итоговая
конфигурация использует внутренний порт pgAdmin `5050`. Внешний
`/admin/` и остальные маршруты сохранились при смене порта.
Два первых бонуса реализованы в статике NGINX: Markdown-it визуализирует
README, а `/status` показывает показатели `/status/raw` с графиком и обновлением.
Третий бонус не входит в согласованный объём.

Итоговый запуск проверен на чистой копии с пустыми томами. Для следующих
лабораторных доступны [команды запуска](../README.md#запуск-с-nginx),
[таблица маршрутов](routing.md) и [HTTP-проверки](../tests/stand/check_proxy_routes.py).

## Active Coursework Context

- `TAD-Lab2` is a historical Testing and Debugging branch. It contains
  the testing work committed in `84df6ad` and the WebLab#1 project updates merged
  from `lab1` (`1e503b4`) by synchronization commit `ec1d828`.
- Testing Lab1 provides component-organized unit tests, tagged PostgreSQL
  integration tests, generated service mocks, and the report/coverage workflow
  in [docs/testing.md](testing.md). Test source files are component-owned;
  `artifacts/lab1/` is an ignored report directory, not an application dependency.
- Testing Lab2 is not WebLab#2. Its assignment is
  `/home/roman/bmstu/7sem/testing/labs/2.pdf`. The branch implements real
  PostgreSQL service integration, API-fixture pytest E2E, a container runner,
  shared/exclusive cleanup and recovery, Allure 2, and GitHub Actions; see
  [docs/testing.md](testing.md). Local normal/failure/recovery checks and
  GitHub Actions unit/integration/E2E, recovery and Lab1 reports passed on
  2026-10-13; see the linked testing documentation for the actual cloud run.
  Future commit/push still requires approval. Evidence belongs in ignored
  `artifacts/lab2/`, not business code.
  Do not create OpenAPI, SPA, or later WebLabs artifacts for a testing task.
- Testing Lab5 was submitted on 2026-12-11. The `TAD-Lab5` branch adds Russian
  pytest-bdd authentication scenarios, optional email confirmation through SMTP,
  persistent lockout and recovery, temporary technical users and GitHub Actions
  Secrets. The [submitted CI run](https://github.com/beastixq/marketplace/actions/runs/48741804650)
  passed all 20 E2E cases. The post-submission policy configuration and SMTP
  acceptance handling are described in [setup](setup.md) and [testing](testing.md).
  The historical branch remains available; no subsequent testing lab has been selected.
- The WebLabs context and accepted decisions below are retained as product and
  architecture context. Historical acceptance/check records are not new checks
  on the merged testing branch.

## Goal, Scope, And Current State

- Product: an online marketplace where independent sellers publish products and
  buyers use a shared catalog, draft cart, checkout, mock payment, and reviews.
  Seller, admin, and analyst workflows also exist. PostgreSQL is the source of
  truth; Redis is an optional product cache.
- The PPO baseline is preserved at tag `ppo-final`; `main` retains its earlier
  agent guidance. Work for WebLabs belongs on `lab1` or later task branches.
  Do not rewrite the baseline or assume features exist merely because a lab
  requires them.
- Selected submission path: **Backend (solo), WebLab#1–#6**. WebLab#1 includes
  rough future web screen sketches; WebLab#7–#9 are outside the chosen
  submission path unless the student later expands scope.
- Current application: one Go HTTP process serves JSON routes under `/api/v1/`
  and a server-rendered MPA under `/`; `cmd/techui` is a console client of the
  service layer. The MPA is the legacy interface for WebLab#4. A separately
  deployed SPA and its generated browser API client belong to WebLab#8.
- Current state has no approved WebLab OpenAPI YAML. The student selected two
  WebLab#1 architectural decisions, recorded in [the ADR catalog](adr/README.md). The existing API
  inventory and PPO diagrams are inputs to WebLab#1/#2; verify them before
  treating them as accepted results. Treat unverified requirements and future
  designs as plans.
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
| [WebLabs 2026 assignment](../WEB_labs/WebLabs_2026_AI_transformation.docx.pdf) | Normative requirements for WebLab#1–#9 and the AI track. |
| [PPO technical assignment](tz.md) and [project README](../README.md) | Historical PPO product context; reconcile with WebLabs before reuse. |
| [Current API inventory](api-contracts.md) | Implemented JSON routes and conventions; not the approved OpenAPI 3.1 YAML required in WebLab#2. |
| [Current architecture](architecture.md), [project map](project-map.md), [order lifecycle](order-lifecycle.md) | Verified PPO implementation context. |
| [WebLab#1 ADRs](adr/README.md) | Student-selected stock reservation and draft-cart decisions, with alternatives and consequences. |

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
checkout. At that handoff, extra files from diagram refinement required
separate agreement.
Keep artifact acceptance distinct from source checks and future runtime checks.
Application code and later labs are outside the WebLab#1 documentation scope.
For commit preparation, follow [Git Commits](style-guide.md#git-commits).
Reuse existing PPO material only after checking it. WebLab#2 then creates and
validates OpenAPI 3.1+ YAML; WebLab#3 implements and contract-tests the API;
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
- Keep [AI_REVIEW.md](../AI_REVIEW.md) short: task, tool/model (or state when the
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
See [setup](setup.md) and [testing](testing.md) for exact prerequisites
and focused commands. These are current PPO commands, not checks for unbuilt
OpenAPI, SPA, proxy, load stand, or services; record those commands only after
their labs create and verify them.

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
versioned handoff. The 46-file set records that historical handoff.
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
