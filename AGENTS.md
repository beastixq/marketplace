# AGENTS.md

Каноническая точка входа для агента marketplace. Подробные правила находятся
в связанных документах; условия их чтения перечислены ниже. При изменении
агентных инструкций синхронизируйте ссылки в `.codex/agents/*.toml`.
Дублирующие `AGENTS.md` в слоях не создавать. `DBCourseWork/AGENTS.md` сохраняет
отдельные правила оформления отчёта.

## Совместная работа с агентом — режим по умолчанию

- Все лабораторные и изменения проекта выполняются итеративно,
  небольшими или средними задачами. Большие цели сначала разбиваются
  на отдельно согласуемые итерации.
- Перед каждой итерацией агент предлагает цель, границы изменений,
  ожидаемый результат и способ проверки. Работу начинает после
  явного подтверждения пользователя.
- Пользователь принимает решения. Агент объясняет проблему,
  рассматривает разумные варианты, их последствия и рекомендует
  подход. Любое новое решение согласовывается до реализации.
- Работа идёт по этапам: обсуждение, реализация, проверка, разбор
  результата. Переход к следующему этапу или итерации требует
  подтверждения пользователя.
- Пользователь может заранее одобрить несколько этапов и решений.
  Уже одобренное повторно согласовывать не требуется; расширять
  это одобрение на новые решения нельзя.
- Если при реализации обнаружился новый выбор, необходимость
  расширить задачу или изменить согласованный подход, агент
  останавливает зависимую работу и обсуждает это с пользователем.
- Кто выполняет команды проверки — пользователь или агент —
  согласовывается для текущей итерации.
- Обнаруженные проблемы вне текущей итерации фиксируются отдельно.
  Агент не исправляет их попутно без согласования.
- Агент проверяет предложения пользователя и аргументированно
  возражает при необходимости. Подтверждение пользователя
  не заменяет технический анализ.
- Реализовывать только согласованную задачу, выбирая самое простое корректное
  решение. Новые защиты, абстракции, артефакты и служебные механизмы должны
  решать конкретное требование или подтверждённую проблему; предполагаемое
  будущее удобство само по себе не оправдывает усложнение.
- Исходники тестовых прогонов не архивировать и не сохранять в диагностике.
  Локальный runner монтирует рабочую копию; CI получает выбранный commit.

## Текущий проект и учебный трек

- Marketplace — Go API под `/api/v1/` и серверный MPA под `/`; PostgreSQL —
  источник истины, Redis — необязательный кеш товаров. `cmd/techui` вызывает сервисы.
- Рабочая ветка тестирования — `TAD-Lab2`. ЛР2 по тестированию не является WebLab#2.
  Задание: `/home/roman/bmstu/7sem/testing/labs/2.pdf`. Перед работой по требованиям
  прочитайте его и [docs/testing.md](docs/testing.md); неоднозначность согласуйте.
- ЛР1 содержит компонентные unit/SQL-тесты и отчётность; ЛР2 добавляет настоящие
  PostgreSQL service integration, pytest E2E, Docker, Allure и GitHub Actions.
  Фактический ручной статус: [проверочный сценарий](docs/testing-lab2-checklist.md).
  Старый облачный успех не доказывает текущую незакоммиченную рабочую копию.
- Артефакты проверок: игнорируемые `artifacts/lab1/` и `artifacts/lab2/`.
  Бизнес-код не должен зависеть от лабораторных работ.
- Миграции стенда выполняются Goose CLI хоста через `make migrate`; в CI CLI
  устанавливается отдельным шагом. Тестовый PostgreSQL опубликован в конфигурации
  на `127.0.0.1:5432`, изолированные запуски получают свободный порт автоматически.
  Migration-образа и migration-контейнера нет. Применение нового порта к работающему
  общему стенду требует явного обновления оператора; статус — в проверочном сценарии.
- Для WebLabs выбран Backend solo, WebLab#1–#6. SPA, OpenAPI и последующие WebLabs
  не добавлять в задаче тестирования. Перед WebLab, работой с отчётами/диаграммами
  или пересмотром прежних решений прочитайте [контекст курсов](docs/agent-coursework.md)
  и задание активной лабораторной. PPO baseline `ppo-final` не переписывать.

## Где читать подробности

Читать относящиеся к задаче разделы, а не все документы подряд.

| Задача                                               | Обязательный вход                                                                                                                                     |
| ---------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Изменение/ревью кода, SQL, тестов или инфраструктуры | [Правила агента](docs/agent-development.md), [архитектура](docs/architecture.md), [стиль](docs/style-guide.md)                                        |
| Структура проекта и wiring                           | [Карта проекта](docs/project-map.md)                                                                                                                  |
| Тесты, отчёты и демонстрация ЛР2                     | [Тестирование](docs/testing.md), [проверочный сценарий](docs/testing-lab2-checklist.md), [соответствие PDF](docs/testing-lab2.md)                     |
| Заказы, оплата, резервирование и отзывы              | [Жизненный цикл](docs/order-lifecycle.md), [платежи](docs/payments.md)                                                                                |
| API/DTO или MPA                                      | [Инвентаризация API](docs/api-contracts.md), разделы Handler/Web в [правилах](docs/agent-development.md)                                              |
| SQL, роли, схема, миграции                           | [База данных](docs/database.md), [схема](docs/db-schema.md)                                                                                           |
| Redis и инвалидирование                              | [Кеш](docs/cache.md)                                                                                                                                  |
| Запуск, конфиг и сбои                                | [Настройка](docs/setup.md), [диагностика](docs/troubleshooting.md)                                                                                    |
| Баги, техдолг, передача разработчику                 | [Известные проблемы](docs/known-issues.md), [передача бага](docs/bug-handoff.md), [идеи](docs/ideas.md), [история багов](docs/bugs-history/README.md) |
| Подготовка релиза/сдачи                              | [Проверки выпуска](docs/release-process.md)                                                                                                           |
| Учебное ТЗ и пояснительная записка                   | [ТЗ](docs/tz.md), [РПЗ](docs/RPZ.md), для DBCourseWork — его AGENTS.md                                                                                |
| WebLabs, отчёты, диаграммы, AI track                 | [Контекст курсов](docs/agent-coursework.md), [AI review](AI_REVIEW.md)                                                                                |

При расхождении требований, документации и кода применяйте
[Documentation Style](docs/style-guide.md#documentation-style). Реализованное,
запланированное, проверенное агентом и принятое пользователем отмечайте раздельно.

## Обязательные технические границы

- Поток вызовов: `handler/web/techui → service → repository`.
  Зависимости исходников: `handler/web/techui → service ← repository`.
- Сервис владеет контрактами. Production service не импортирует реализации
  репозиториев, pgx/pgconn, SQLSTATE и имена ограничений. Контракт метода
  документируется на интерфейсе, механизм — на реализации.
- Бизнес-правила принадлежат service; SQL и преобразование ошибок БД — repository.
  Handler/Web не обращаются к repository, не инвалидируют кеш и не знают БД.
  DB rows, domain model, DTO и view data не смешивать.
- SQL параметризовать; применять squirrel. Исключения и правила запросов описаны
  в [Repository Layer](docs/agent-development.md#repository-layer).
- Старые миграции не редактировать без явного запроса. Изменения схемы — новые
  последовательные Goose-файлы, с соответствующими тестами и документацией.
- Generated mocks не редактировать вручную. Тесты организовывать по компонентам,
  переиспользовать имеющиеся helpers/fixtures; правила пакетов и тегов —
  в [Service Layer](docs/agent-development.md#service-layer) и [testing.md](docs/testing.md).
- Текущий кеш: `products:{id}`, 5 минут. Stock/review могут быть устаревшими до TTL.
  Новые session/catalog/category keys попутно не добавлять; подробности в docs/cache.md.

## Engineering Workflow And Test Infrastructure

Моделируем реальную работу разработчика, QA и DevOps: разделяйте сборку приложения,
развёртывание стенда, запуск тестов, восстановление и отчётность. Постоянный стенд
разворачивается корневым `docker compose up -d`; конфиг — `config/docker.yaml`,
данные PostgreSQL — именованный том. Общим тестам не нужен `stand.json`.
Перед изменением стенда/controller прочитайте оставшиеся TD-003 и BUG-005
в [известных проблемах](docs/known-issues.md) и согласованные решения выше.

По умолчанию тесты используют работающий общий стенд; временное окружение выбирается
явным `-isolated`. Общий стенд не должен скрыто перезапускаться или восстанавливаться
поверх ручных данных. Два независимых стека не доказывают безопасность параллельных
integration на одной БД. Подробные ограничения — в [правилах](docs/agent-development.md#engineering-workflow-and-test-infrastructure).

## Рабочая область и чтение

Ищите сначала через `rg`; читайте нужные символы/фрагменты. Не загружайте целиком
generated mocks, зависимости, большие fixtures, PDF и отчёты без причины.
Основная область — `cmd/`, `internal/`, `migrations/`, `config/`, `docs/`,
а для тестовых задач также `tests/`, `scripts/testing/`, Compose и workflows.
Учебные архивы, старые диаграммы и сгенерированные материалы читайте только
по задаче; конкретные исключения — в [Default working scope](docs/agent-development.md#default-working-scope).

## Git и делегирование

- Сохраняйте пользовательские изменения. Для commit/push нужно отдельное разрешение;
  перед коммитом согласуйте точный список файлов.
- Перед подготовкой коммита прочитайте [правила коммитов](docs/style-guide.md#git-commits).
- Субагентов используйте только по явной просьбе пользователя. Доступны
  `go-backend-dev`, `frontend-dev`, `architecture`; их инструкции находятся
  в `.codex/agents/`. Подробности — [Custom Subagents](docs/agent-development.md#custom-subagents).

## Проверки

Команды выбирайте по согласованной итерации; не считайте перечисление команд
свидетельством их выполнения. Базовые: `go test ./...`, `go vet ./...`,
`git diff --check`, `docker compose config -q`.
DB-backed тесты требуют миграций и `DATABASE_URL`; unit выполняются без БД.
Точные команды и ограничения — в [setup](docs/setup.md) и [testing](docs/testing.md).
Не создавайте тесты только ради механических правок или проверки текста документации.


### Code Quality Gate

Before presenting an implementation as complete, review all
changed code against `docs/style-guide.md`.

The review must cover:
- Clear responsibilities and appropriate function boundaries.
- Readability, naming, and idiomatic language usage.
- Duplication, unnecessary complexity, and hidden side effects.
- Resource ownership, cleanup, and error propagation.
- Consistency with the project's architecture and existing conventions.
- Correctness of tests and appropriate automated checks.

Passing tests, successful execution, and a minimal diff do not
by themselves mean an implementation is ready for acceptance.

Fix maintainability problems introduced by the current change
before presenting the result. Report existing out-of-scope problems
separately rather than silently expanding the task.

Do not create additional documentation, abstractions, or test
infrastructure solely to demonstrate compliance with this checklist.
