# Testing

## Main Commands

Run the default Go tests:

```bash
go test ./...
```

Run the unit suite, including randomized and dependency-offline modes:

```bash
make test-unit
make test-unit-shuffle
make test-unit-offline
```

`make tools` downloads dependencies once. The offline command sets `GOPROXY=off`
and requires dependencies and the Go toolchain to be cached. This disables
module downloads; it is not an operating-system network restriction. Service
and repository unit tests replace external dependencies with doubles.

Generate test results and coverage reports:

```bash
make test-artifacts
```

`make lab1` remains an alias. The output directory is `artifacts/lab1/`:

| File | Use |
| --- | --- |
| `test-results.html` | Browser-readable results, search, failure output and shuffle seeds. Counts leaf cases rather than parent suites. |
| `unit-tests.xml` | JUnit-compatible input for CI/reporting tools. Not a browser report. |
| `unit-tests.jsonl` | Go test events used to generate the HTML results. |
| `coverage.html` | Coverage of source code; separate from test results. |
| `coverage.out`, `coverage.txt` | Standard Go statement coverage profile and function summary. |
| `branch-coverage.txt` | Boolean branch outcomes from gobco. |

`make test-report` runs tests and produces XML, JSONL and HTML, including HTML
when tests fail. `make test-report-html` regenerates HTML from an existing JSONL
file without running tests. `cmd/testreport` is the local HTML renderer; it uses
the standard library and needs no browser-side services or external assets.

In sandboxed environments where the default Go build cache is not writable, use:

```bash
GOCACHE=/tmp/marketplace-go-build-cache go test ./...
```

Run focused packages:

```bash
go test ./internal/service/...
go test ./internal/handler/...
go test ./internal/web
go test ./internal/repository
```

Check formatting whitespace before committing:

```bash
git diff --check
```

## Repository Integration Tests

Repository unit tests live in `*_repo_unit_test.go`, use `pgxmock`, and run
without a database or `DATABASE_URL`. Tests in `*_repo_integration_test.go`
exercise real SQL, constraints, triggers, and transactions. They carry the
`integration` build tag and require PostgreSQL. `testmain_test.go` owns the
entrypoint with a no-op default setup; the tagged `testmain_integration_test.go`
registers database initialization and shared integration fixtures. The setup
hook avoids duplicate declarations in gobco's test-file analysis.

For the standard PostgreSQL and Redis run, use `make test-integration`.
To run repository tests directly, set `DATABASE_URL` to an already migrated,
dedicated test database and use `make test-repository-integration`. Do not point
either test suite at the application's database.

Do not replace the integration suite with mocks when database behavior is the
point of the test. The two suites are complementary: unit tests cover public
repository behavior and error translation; integration tests prove that the
queries and database guarantees work against PostgreSQL.

### Verify PostgreSQL Execution

A direct tagged `go test` can succeed with skips when `DATABASE_URL` is missing
([TD-005](known-issues.md#tad-td-005-integration-пропускаются-при-отсутствующем-database_url)).
Use a migrated PostgreSQL instance and verify the relevant cases actually ran.
The container runner rejects missing packages, missing cases and skips.

## Service Tests

Service unit tests cover business rules with doubles or generated GoMock mocks.
Place v2 business behavior in `internal/service/v2`; shared actor checks live in
`internal/service`. Tagged tests in `internal/service/v2` build the real service
and repositories. They require a migrated `V2_DATABASE_URL` and `V2_REDIS_ADDR`;
the managed runner supplies both for the test stand. When invoking both packages
directly, use `-p=1` and [verify execution](#verify-postgresql-execution).

Use the service's own package only when intentionally testing unexported helpers.

Examples of service behavior to test:

- Ownership checks.
- Role and permission rules.
- Order lifecycle transitions.
- Cart and checkout invariants.
- Payment validation.
- Error wrapping and `errors.Is` behavior.

## Handler And Web Tests

API handler tests should focus on:

- Request parsing and validation.
- DTO shape and status code mapping.
- Service error mapping.
- Auth/role behavior where the handler owns transport behavior.

Web tests should focus on:

- Template parsing and rendering.
- View data shape.
- Redirects after POST.
- Form validation and error display.

Existing web tests live in `internal/web/web_handler_test.go`.

## Generated Mocks

Generated mocks live under `internal/mocks/service/` and should not be edited manually.

Mock generation directives live near service-owned interfaces and ports:

```bash
go generate ./...
```

Regenerate mocks after changing a service interface or port interface, then run the affected tests.

## Test Design Rules

- Test files belong to a component, not a coursework assignment or report.
- Use `Test<Component>_<Method>` for a method suite and `t.Run` for its scenarios.
  Service/repository integration suites add `_Integration` to avoid collisions when
  both test types are compiled together.
- Unit scenarios isolate a behavior and show setup, the action under test,
  and assertions. Use blank lines to separate the stages where useful.
- Integration and E2E scenarios can exercise a sequence when the behavior under
  test is a state transition, a transaction, or a user workflow. For Go
  integration, [verify the PostgreSQL cases ran](#verify-postgresql-execution).
- Create gomock controllers and mocks inside each scenario so expectations and
  cleanup belong to that scenario.
- Keep different public entrypoint contracts when useful, but share lookup
  fixtures/case tables rather than duplicating the same error-handling matrix.
- Keep service-only test builders next to the service they exercise.
  `internal/testsupport` is for helpers actually shared between packages.
- Put broad business behavior tests at the service layer.
- Put SQL/constraint behavior tests at the repository layer with a real database.
- Put transport behavior tests at handler/web layer.
- Keep tests table-driven when it improves clarity.
- Do not assert implementation details when a public behavior assertion is enough.

Integration's shared fixture owns the PostgreSQL pool, exact account cleanup and
typed service composition. Component files own their data builders and persistence
assertions. Register cleanup ownership before a creating call; a failed subsequent
lookup must not leak the account. Negative role checks use otherwise valid input.

Test-data techniques are described here rather than encoded in test names:

| Scenario group | Technique and example |
| --- | --- |
| Normal valid results and distinct invalid input classes | Equivalence partitioning: successful lookup, absent resource, wrong payment amount. |
| Empty updates/lists, pagination limits, quantity and time limits | Boundary values: no changed fields; stock exactly sufficient/insufficient; expired payment. |
| Actor role, ownership, purchase prerequisites | Decision table: own product vs another seller's product; buyer vs seller/admin. |
| Order lifecycle and transaction outcomes | State transitions: pending to cancelled; already-paid callback; commit vs rollback. |
| Dependency query/scan/iteration/exec faults | Error guessing: a list query succeeds but scanning or iteration fails. |
| Several sellers or filters in one valid fixture | Ordinary equivalence cases unless the test explicitly varies independent factors; multiple fields alone do not make a combinatorial test. |

London-style service tests use gomock expectations on outbound ports. Pure
order-transition tests exercise actual functions without mocks or stubs.
Unit and integration checks of the same repository method are complementary,
not duplicate coverage of the same boundary.

## Python Infrastructure Tests

`scripts/testing/` contains the host controller, container runner and result
processing. Their Python infrastructure unit tests live in `tests/unit/`.
Match the existing `unittest.TestCase` and `unittest.mock` conventions where
they are used. The unit stage collects these tests with pytest. With the
project's test dependencies available, run the full Python unit suite with
`python3 -m pytest -q tests/unit` or a focused check such as
`python3 -m pytest -q tests/unit/test_runner.py`.

Use subprocess doubles to check commands, stage ordering and failure handling.
Use an owned isolated stand when the change needs to prove Docker lifecycle,
PostgreSQL recovery or cleanup after interruption. Read
[Data Ownership And Recovery](#data-ownership-and-recovery) before changing those
paths. The product E2E tests live in `tests/e2e/`.

## Deployed Stand Checks

`tests/stand/` contains independently runnable checks of a deployed stand:
proxy routes, read balancing and roles, physical replication, mirror routing,
cache headers, monitoring, writer outage and replication lag. Run these
against an explicitly selected disposable Compose project as described in
[README](../README.md). They are not part of the standard unit/E2E suite.
Load-test scenarios and their runner live in `tests/loadtest/`.

## Go Test Processes And Ordering

`go test` builds one test binary and starts one process per package. Package
build/test concurrency is controlled by `-p`. Within one test binary,
`-parallel` limits only tests that call `t.Parallel`; the current suites do not,
so tests and subtests within a package are sequential. `GOMAXPROCS` controls the
Go scheduler, not the number of test binaries.

`-shuffle=on` randomizes top-level test and benchmark order and prints the seed.
It does not shuffle a table's loop or its `t.Run` calls: scenarios run in the
order the test calls them. Re-run with `-shuffle=<seed>` to reproduce the same
top-level order. Fixtures and mocks must still be independent per scenario.

Show just the executed test binaries and their count:

```bash
make test-processes
```

The target runs tests with `-count=1 -x`, saves the otherwise noisy trace to
`artifacts/lab1/processes.log`, and prints only binary executions. The current
`UNIT_PACKAGES` set starts six test processes: service, repository, config,
logging, middleware and web. This count excludes the Go driver and build tools.
`go test ./...` additionally runs the report-renderer tests, so its count can
differ. Use `make test-processes UNIT_PACKAGES='./...'` to inspect that command.

## Coverage

The standard Go profile reports covered statements/basic blocks and provides a
line-oriented HTML view. `gobco -branch` is run separately because the standard
tool does not report true/false branch outcomes. The native percentage is
statement coverage, not an exact physical-line percentage. No percentage gate
is applied; add missing meaningful behaviors and reachable failure cases,
rather than mocking query builders solely to execute defensive branches.

## Container Test Stand

Testing Lab2 is separate from WebLab#2. The root `docker-compose.yml` deploys
API, PostgreSQL 16.11 and Redis 8.6. `docker-compose.test.yml` adds only the test
runner. Deployment works without the controller, `TEST_RUNTIME_ROOT` or `stand.json`.

[Setup](setup.md#local-services) covers first deployment, image updates,
configuration, ports and volume retention. Prepare or update the shared stand
explicitly. Test commands that use it attach to the running services.

The runner image contains Go, pytest/pytest-bdd/requests, Allure and capture tools; Python
versions are pinned in `tests/requirements.txt`. Test commands additionally need
host Python 3 and make. Isolated provisioning needs host Goose CLI (verified
3.26.0; CI installs the official binary with checksum verification). Migrations
use `make migrate`; neither a migration container nor Goose in the test image is
needed. First use builds the test image; later commands reuse it and Go caches.

Isolated runs select unique names and automatically assigned ports through Compose
variables. The controller records the selected DB port/Goose version, prepares
tests, applies SQL from the working directory or exact CI checkout, builds a
revision/content-tagged API image and performs snapshot/recovery. It does not
archive source code. Local tests mount the working repository; CI fetches the
requested commit in the test container. Application configuration stays in Compose.

```bash
make test-stand-up                         # explicitly prepare the persistent laptop stand; print UI URL
make test-integration                      # temporary stand; Go integration without Allure HTML
make test-integration-report               # same tests plus Allure HTML/history
make test-e2e                              # common stand; API fixtures, no Allure HTML
make test-e2e-report                       # same E2E plus Allure HTML/history
make test-integration-isolated             # temporary stand → tests → removal, no Allure HTML
make test-integration-isolated-report      # isolated integration plus Allure HTML/history
make test-e2e-isolated                     # temporary stand → E2E → removal, no Allure HTML
make test-e2e-isolated-report              # isolated E2E plus Allure HTML/history
make test-bdd                             # only BDD scenarios on an existing email-enabled stand
make test-bdd-report                      # same BDD scenarios plus Allure HTML/history
make test-bdd-isolated                    # only BDD scenarios on a private email-enabled stand
make test-bdd-isolated-report             # private BDD scenarios plus Allure HTML/history
make test-all                             # isolated unit/integration → E2E on the common stand
make test-all-isolated                    # separate temporary environments for the three stages
make test-unit-isolated                   # unit/offline/vet/Lab1 coverage in a test container, no services
make test-traffic                         # common stand: curl purchase + verified PCAP, no HTML
make test-traffic-report                  # same capture plus Allure HTML/history
make test-traffic-isolated                # the same capture in a temporary environment
make test-traffic-isolated-report         # isolated capture plus Allure HTML/history
make test-infra-check                      # internally owned acceptance stands, deliberate failures
make test-restore RUN_ID=<interrupted-run>  # retry the recorded run's recovery
```

Every command gets a unique `RUN_ID`; an explicit ID must not already exist.
`test-integration` and `test-integration-report` use temporary stands, just like
their `-isolated` aliases. The runner receives `DATABASE_URL` and
`V2_DATABASE_URL` for that stand's PostgreSQL and `V2_REDIS_ADDR` for its Redis.
The common stand is never selected for Go integration. E2E and traffic commands
without `-isolated` attach to the explicitly configured common Compose project
(default: `marketplace`); they do not restart services, apply migrations, take a
stand-wide lock, restore a snapshot or flush Redis. Only temporary test/report
containers launch. Prepare the stand explicitly with the v2 schema and a catalog
category before running shared E2E or traffic.

Test-container stdout and stderr are streamed to the invoking terminal and saved
to the stage log (`integration.log`, `e2e.log`, etc.) at the same time. Go uses
the standard verbose format: test/subtest names, their output, PASS/FAIL/SKIP
and the final summary are visible during execution. A failing container still
returns a nonzero status; saving the log does not hide failures.

Integration/E2E/traffic commands generate Allure HTML only with the `-report` suffix.
Both variants run tests and preserve original results, stage logs/statuses and
server logs. Cleanup and isolated snapshot/recovery are the same; a report-enabled
run also renders Allure after test failures and updates branch history. Plain runs
do not start the report container or update history. Full `test-all`/`test-all-isolated`
and explicit recovery commands retain report generation;
CI continues to use the full isolated command with reports.

Commands with `-isolated` create a new private stand with an automatically unique
internal name. They own PostgreSQL/data, Redis, API and the Docker network, prepare
migrations, run the requested tests and remove their Docker resources after verified
recovery. They never select or stop the common stand. Parallel invocations require
no names or ports from the operator. Reports, recovery evidence and reusable image/
build caches remain available. A recovery failure keeps resources for diagnosis
and makes the command unsuccessful rather than pretending cleanup succeeded.

`STAND_ID` and `--stand-id` are no longer public selectors; the controller does not
read that environment variable. Mode is selected only by the command name. Internal
IDs remain in diagnostics/recovery records so cleanup knows which resources it owns.
The common stand uses these container names and localhost bindings:

| Container | Host address |
| --- | --- |
| `marketplace-api` | `http://localhost:8080` |
| `marketplace-db` | `127.0.0.1:5432` |
| `marketplace-cache` | `127.0.0.1:6379` |

The system Redis service must be stopped before publishing Docker Redis on 6379.
On this laptop the operator disabled it with
`sudo systemctl disable --now redis-server.service`. Start/stop an existing API
container with `docker start marketplace-api` / `docker stop marketplace-api`;
follow its logs with `docker logs -f marketplace-api`. Creation/update uses ordinary `docker compose up -d` / `docker compose up -d --build api`.
The common Compose project is `marketplace`.

Isolated container names and host ports are allocated independently; they do not
reuse the common names or ports. Runner image tags depend on
Dockerfile/requirements/bootstrap contents, so different checkouts do not replace
each other's differently configured runner. Images and Go caches remain reusable.

Shared E2E/traffic runs have no stand-wide lock or recovery gate. Each run gets its
own ID and fixtures automatically; an explicit `RUN_ID` is optional and must be
unique. Another run's unfinished cleanup does not block E2E or manual work.
`test-integration` never attaches this suite to the persistent application
database. `scripts.testing.acceptance` may reuse a TAD-owned test stand through a
private controller entrypoint: its `stand.json` must match the requested stand ID
and Docker Compose project, the controller rechecks ownership under an exclusive
lock, and unresolved recovery blocks mutation. There is no public stand selector
for Go integration.

Local runs mount the working repository directly; they create no `source.tar`.
CI fetches the commit selected by `TEST_COMMIT_SHA` from `TEST_REPOSITORY_URL`.
Run metadata distinguishes working-tree tests from a CI Git checkout. Temporary
run/cache files use `/tmp/marketplace-test-runtime` by default; `TEST_RUNTIME_ROOT`
may relocate only that test infrastructure. It does not locate application config
or PostgreSQL data. Results are copied to `artifacts/lab2/<RUN_ID>/`, excluding CI
workspace source and credentials. Preserve snapshots of unfinished isolated runs.
Directories are execution records, not a list of live stands: `check-*` includes
deliberate failures/repeats/parallel checks; `ci-*` identifies cloud runs; `history`
holds report history. Start with the relevant run's `stages.json`, `recovery.json`
and, for a report-enabled run, `allure-report/index.html`. Local retention is manual: do not remove recovery
snapshots of unfinished runs. Existing diagnostic directories are not auto-deleted.

### Data Ownership And Recovery

`shared`: fixtures register unique synthetic accounts through `POST /api/v2/users`
with passwords generated in memory for each scenario, not read from the repository.
The purchase fixture registers a buyer and seller, then obtains their tokens
through `POST /api/v2/tokens`. It creates a seller profile,
product and address; the scenario creates the cart, checkout and review. V2
requires a product category. Managed E2E stands create `c1` before the snapshot
only when the catalog has no categories; shared fixtures select an existing
category and never create or delete categories. The manifest is saved before
registration and updated with IDs from API replies and the UUID before checkout.
JWT claims are not used to discover user IDs.

Pytest registers finalization before arrangement. The host can retry cleanup
after a killed test process. PostgreSQL cleanup matches fixture emails against the
run marker, checks role, name and known IDs, and locks fixture rows. It refuses
foreign order, review or product references and deletes only confirmed rows,
including the checkout receipt matched by the buyer and UUID. It never resets
shared sequences or clears Redis. Exact receipt and product-revision cache keys
are based on rows confirmed by SQL and stored in the manifest before Redis
deletion, so a transient Redis error can be retried after PostgreSQL cleanup.
Temporary tokens are kept in private runtime credential files to check for
HTTP 401 after deletion, then removed; they are excluded from published artifacts.
On a foreign-link refusal, retain diagnostics and resolve the foreign activity
before retrying. Do not edit the cleanup query to delete foreign data.
The HTTP 401 check confirms rejection of issued tokens after the test account is
deleted; it does not permanently revoke those tokens. Exclusive sequence
restoration can later reuse an ID; raw captures are sensitive even after cleanup.
Shared isolation protects ownership, not global catalog/analytics counts: manual
testers may temporarily see synthetic products/orders. Use an isolated run
for exact whole-platform aggregates. Never buy a synthetic test product from a
manual account; if that happens, cleanup refuses foreign links and keeps evidence.

`isolated` (exclusive ownership): the automatically created environment has no
manual users. Its internal lock serializes its own maintenance only; it is not a
lock on the common stand. The host controller
stops the API/expiration worker, snapshots PostgreSQL after migrations and before
tests, then runs integration packages sequentially (`-p=1`). The API starts for
E2E. Regardless of success/failure/interruption, it stops writers, restores through
`pg_restore` with ownership and grants preserved, flushes only this stand's Redis,
and compares schema ACL/owners and complete dumped data including
sequences and Goose migration rows with baseline. Recovery is completed only after
HTTP readiness and synthetic-token checks pass. Recovery failure
makes the command fail and keeps the stand for diagnosis. Verified recovery returns
the API to readiness and checks synthetic tokens before removing the temporary
Docker resources. The common stand remains untouched.

If the host controller is SIGKILLed, run `test-restore` with its ID. It removes
only known orphan runner names for that run, restores the saved snapshot and marks
an unfinished stage `broken` and unstarted stages `skipped`, then regenerates the
report. Power loss does not guarantee immediate restoration. After an isolated
failure, recover only its recorded temporary environment, not the common stand.
Legacy recovery records from earlier exclusive runs on the common stand still
require a no-manual-writes window; restoring those snapshots would undo later work.
Exclusive commands refuse a stand with an unfinished recovery record, even after
the dead host process releases its lock. Repeating `test-restore` after successful recovery is a
non-mutating no-op: it must not overwrite later manual changes. Resource ownership
is rechecked after acquiring the stand lock before deciding whether teardown is safe.
Shared runs also persist recovery intent before fixtures: the same `test-restore`
removes their orphan runner and retries only their addressed cleanup/401 checks,
without stopping the common API, resetting PostgreSQL or flushing Redis. Shared
E2E/traffic and addressed shared recovery do not acquire a stand-wide lock or wait
for another run's cleanup. Parallel manual work remains allowed. An unsuccessful
cleanup still makes its own run fail and must be retried with its `RUN_ID`.
Recovery requires
the stand/runtime storage to remain available; preserve the saved artifacts if
runtime storage is lost. Do not restore an old snapshot over new manual work.

### Scenarios And Reports

Go integration covers v2 PostgreSQL persistence and real Redis behavior,
including auth and live roles, stock reservation, concurrent checkout and
shipping, checkout replay and address snapshots, payment deadlines, and
product-cache revisions. The runner requires tagged cases in both
`internal/repository` and `internal/service/v2` and refuses skipped suites.

`tests/e2e/test_purchase.py` drives the v2 API: token → cart → checkout with
`Idempotency-Key` → payment link → mock-bank callback → ship → deliver → review.
It checks the order's buyer, seller, address snapshot, total and fixed
purchase-price details, then reads the saved review. Shipping and delivery
use two JSON Merge Patch requests and verify the resulting status separately.
Allure distinguishes fixture setup from assertion failures and attaches
redacted HTTP exchanges. `purchase.py --curl` invokes the same pytest scenario
with curl, including fixtures and finalization. Crash checkpoints live in
`tests/e2e/faults.py` and `internal/service/v2/stand_recovery_integration_test.go`.

`tests/e2e/features/authentication.feature` defines Russian-language Gherkin scenarios for
registration and sign-in, incorrect credentials, protected profile access,
session-specific logout, scheduled password change, rejected password changes,
and deletion of an account. The pytest-bdd steps in
`tests/e2e/test_authentication.py` drive the real v2 HTTP API. Each scenario
owns its account and uses the same manifest-based cleanup as purchase E2E.
Most test account passwords in these E2E scenarios are generated at runtime.
One technical-account scenario instead reads `E2E_TECHNICAL_PASSWORD` from the
environment, registers a unique temporary buyer, signs in and checks its profile.
It uses the same guaranteed fixture cleanup. HTTP attachments redact password
fields and bearer credentials; scenario names and example tables contain only
non-secret labels.

In GitHub, configure a repository secret named `E2E_TECHNICAL_PASSWORD` under
**Settings → Secrets and variables → Actions → New repository secret**. Use a
dedicated random test password (8–72 printable ASCII characters), never a real
account password. The E2E job passes the secret only to the test execution step
and its temporary runner container through the environment. A missing secret
fails trusted CI runs; pull requests from forks, Dependabot events and local
runs without the variable skip only this scenario. To run it locally with a
separate generated test password (without entering the value into shell history):

```bash
E2E_TECHNICAL_PASSWORD="$(python3 -c 'import secrets; print(secrets.token_urlsafe(32))')" make test-bdd-isolated
```

The authentication scenarios are automatically collected by the existing
`e2e` job together with the purchase scenario. To run both suites locally
with a private Compose environment and an Allure report, use
`make test-e2e-isolated-report`. The isolated E2E stand and CI require email
confirmation and start Mailpit on a private Docker network. The runner uses
SMTP-delivered mail rather than reading confirmation data from PostgreSQL.
The E2E tests also prove that the initial challenge grants no bearer access,
the confirmation is single-use, password and code attempts share a limit,
and recovery restores sign-in without issuing a JWT. Integration tests use
the controlled service clock to verify the exact lock and code-expiration
boundaries and concurrent single-use confirmation without sleeping for minutes.
They also check the configurable policy with non-default values, SMTP failures,
and completion of an earlier send after its challenge has been replaced.

The shared E2E command still supports a password-only stand. Only scenarios
tagged `@email_auth` require the mail configuration; CI fails if that mode
is not enabled. To select the full E2E suite on a manually prepared private
email-enabled stand, supply `AUTH_EMAIL_REQUIRED=true`. BDD-only commands
select the BDD marker and require email authentication automatically.
The runner reaches Mailpit at its Compose-internal address. The traffic runner and load-test stand
retain their password-only configuration. Each E2E fixture removes only its
own messages by exact recipient in addition to database and cache cleanup.
The two non-isolated BDD commands require an already running email-enabled
stand with Mailpit; they never activate or restart the API. CI always selects
the complete E2E suite.

Runs retain their stages' Go JSONL/JUnit, Python infrastructure JUnit, native pytest
Allure results, stage statuses, server logs, revision metadata and fixture manifests.
Full runs also retain original Lab1 HTML/statement/branch coverage. Report-enabled
runs add `allure-report/index.html` and its sanitized public version. Go JUnit parents are removed only when
leaf results capture their outcome; an independent suite cleanup failure remains
visible. A small JUnit importer supplies `Unit`/`Integration`/`Infrastructure`
hierarchy while preserving Allure's original JUnit history IDs. It does not invent
Go business steps; detailed steps/HTTP attachments belong to the native pytest E2E.
Allure generates the HTML and trends; `cmd/testreport` is not extended.
History is serialized and reused per branch, without overwriting run artifacts.
Pipeline markers live in a separate Infrastructure suite; they are not additional
product scenarios. Reports remain available after test/recovery failures.

Serve an existing Allure report without installing Java/Allure on the host:

```bash
python3 -m http.server 8090 --bind 127.0.0.1 --directory artifacts/lab2/<RUN_ID>/allure-report
```

Open `http://127.0.0.1:8090`; direct `file://` loading can block the report's JSON.

After successful deployment, open [Allure on GitHub Pages](https://beastixq.github.io/marketplace/).
`public-allure-report/` is generated from allowlisted result fields: statuses,
hierarchy, timings and step names, without HTTP attachments, parameters, failure
traces, fixture containers or environment files. History is sanitized too. The
full report/logs/coverage remain in the Actions artifact, not in the Pages upload.
Failed tests still appear as failed on the public site; details require the full
diagnostic artifact. This is static HTML hosting, not an installed Allure service.

`test-traffic` captures only the synthetic client's HTTP connection inside the
server's Docker network, repeats purchase with curl and checks endpoints/statuses
with tshark. Capture contains synthetic credentials/JWTs: confirm account cleanup
before sharing it. Requests/responses in Allure are redacted. Tcpdump uses
`--immediate-mode` and packet-buffered file output (`-U`), then stops through
SIGINT after the purchase. Capture shutdown sends no HTTP probes and does not
disable the host AppArmor profile. The ordinary authenticated profile reads
and post-cleanup rejection checks for all issued tokens remain.

After a successful `make test-traffic`, the terminal prints `PCAP:` followed by the
absolute path to `purchase.pcap`. Open that file in Wireshark; the paired HTTP
requests/responses have already been checked by tshark. If the command fails,
inspect the stage log and capture log in the printed artifacts directory; a
partial PCAP alone does not prove the scenario passed. `make test-traffic-report`
also generates full and sanitized public HTML reports. Branch history is imported
before generation, so there is only one report stage.

On Ubuntu with Rootless Docker, a host AppArmor rule may block this stop operation.
The confirmed kernel diagnostic is `profile="tcpdump"`, `operation="signal"`,
`signal=int`, `peer="rootlesskit"`. After operator approval, add only
`signal (receive) set=(int) peer=rootlesskit,` to
`/etc/apparmor.d/local/usr.bin.tcpdump` and reload the tcpdump profile with
`sudo apparmor_parser -r /etc/apparmor.d/usr.bin.tcpdump`. This requires host
administration once; the test command does not edit host policy or disable it.
A capture that cannot stop is a failed run, not a successful purchase proof.

### CI And Bug Handoff

For manual request attribution, use separate application accounts, not `RUN_ID`.
Authenticated API requests and UI actions publish `user_id` and `role` into the
API container's JSON request logs, alongside method, path, status, timestamp and
remote address. For example, with optional host `jq`:

```bash
docker logs --since 10m marketplace-api 2>&1 \
  | jq -Rc 'fromjson? | select(.user_id == 122)'
```

Map that ID to the developer's known account; `user_id` itself is not a person's
name. Login/public/invalid-token requests may have no actor. Shared credentials
and a common NAT address cannot distinguish people reliably. Automatic fixture
manifests retain synthetic emails/IDs after addressed cleanup, so those logs can
still be traced to a run without logging passwords or JWTs. Service/repository
integration mainly calls Go code, PostgreSQL and Redis directly. Some cases drive
a local HTTP handler in-process; their results still belong in `integration.log`
and Go reports, not the stand API log.

`.github/workflows/testing.yml` uses separate GitHub-hosted jobs on `ubuntu-24.04`:
`unit → integration → e2e`. Native `needs` dependencies skip downstream test jobs
when their predecessor fails. The `report` job has `needs: [unit, integration, e2e]`
and `if: always()`; it assembles available results and marks jobs that did not run
as skipped. No self-hosted runner, registry publication or PAT is needed.

Each job owns its VM. Unit starts only the test container; integration prepares
PostgreSQL and Redis without starting the API, while E2E starts all three services.
Both storage-backed jobs migrate,
snapshot, test and restore their own database before removing it. Setup in a
separate job would not preserve Docker containers for the next job. Local
`make test-all-isolated` runs the stages outside GitHub; each storage-backed
stage gets its own temporary stand.

`.github/actions/run-tests` contains shared stage setup, cached tool-image build,
Goose installation where needed, the single-stage Make command and artifact upload.
`.github/actions/allure-report` downloads stage results/history and renders full
and sanitized reports once. `results.collect_ci_results` combines data; it does
not start tests. Skipped jobs cannot contribute stale results from an earlier
attempt. A failed recovery is an infrastructure failure even if tests passed.
Coverage remains part of the unit stage. Artifacts `testing-unit`,
`testing-integration`, `testing-e2e` contain stage logs/recovery; `allure-report`
contains combined results, HTML and Lab1 coverage. Artifacts are retained for
14 days, history for 30. Docker tool-image layers use the GitHub Actions cache.

Pushes to any branch, pull requests and manual workflow runs trigger tests.
Only non-PR runs publish sanitized HTML to Pages, including a report after test
failures. Pages is one site: the last deployment replaces the displayed report;
branch histories and per-run Actions artifacts remain separate. The publish job
serializes deployments through the `pages-reports` concurrency group.
Pages requires Settings → Pages → Source: GitHub Actions and an environment policy
that permits the branch being deployed. Previously allowed `TAD-*` branches need
no workflow change; other branches may need an operator to extend that policy.
Deployment uses only `pages: write`/OIDC and the job token. Reports/history are
uploaded with `always()` independently of publication.
See the [Lab2 requirement audit](testing-lab2.md) for scope, evidence and limitations.
The revised test job was verified on 2026-10-15 in
[Actions run 38775314127](https://github.com/beastixq/marketplace/actions/runs/38775314127)
at `d28f259`: unit → PostgreSQL integration → pytest E2E and recovery passed;
full/public Allure contain 744 passed and no failed/broken/skipped results, including
Python infrastructure tests. Lab1 reports/coverage and previous history were retained.
The first publication attempt was rejected by the `github-pages` environment's
branch policy (only main was allowed), before executing deployment steps. Test-job
success does not imply publication: check the separate `publish-report` job/site.
The earlier Git bootstrap ownership failure was fixed with an exact container
checkout `safe.directory` and a real-Git regression.
Local success alone is not a GitHub Actions result. Future commit/push requires
separate consent.

See [bug handoff](bug-handoff.md) for minimal reproduction, evidence, retest and
regression. Never create a remote issue just because a local test failed.

`test-infra-check` creates only dedicated stands and verifies three repeat runs,
two concurrent independent full runs, unit fail-fast, partial API arrangement,
guarded cleanup, container termination after committed integration/E2E data,
controller death with explicit recovery, successful next run, history and PCAP.
Its deliberate fault controls (`TEST_FAULT`, `TEST_FAULT_GATE`) are test-only and
unset during normal runs. Simultaneous browser/manual behavior is checked separately
on independent accounts; GUI automation is not the MVP E2E requirement.
The Git-checkout bootstrap unit check runs on the host/CI checkout and checks three
consecutive runner entries with a simulated foreign filesystem owner and an
isolated Git configuration. Local containers now mount the working tree, including `.git`; the bootstrap check
also runs there. PostgreSQL integration skips are never accepted.

## WebLab#3: API v2 contract checks

The default `go test ./...` suite includes v2 transport/client/domain, TUI and
MPA tests. The following explicit gates need dedicated migrated databases;
missing environment variables fail instead of silently skipping:

```bash
make test-v2
V2_DATABASE_URL="$DATABASE_URL" V2_REDIS_ADDR=127.0.0.1:6379 make test-v2-integration
V2_RUNTIME_URL=http://127.0.0.1:8080 V2_RUNTIME_DATABASE_URL="$DATABASE_URL" make openapi-runtime
make openapi-runtime-test
V2_SEED_DEMO_DATABASE_URL="$DEMO_DATABASE_URL" V2_SEED_BULK_DATABASE_URL="$BULK_DATABASE_URL" make test-seed-integration
```

Use distinct dedicated databases for integration, runtime and seeded profiles.
The runtime runner creates synthetic accounts/resources and performs mutations;
it is restricted to loopback. Seed checks read the separately populated demo/bulk
databases and verify that repeat attempts fail without changing row counts.
Legacy migration 003 creates cluster-wide roles: when several test databases
share one cluster, clone a fully migrated template instead of rerunning 003 in
each database. A separate Docker cluster is another valid isolation boundary.

`tools/openapi/runtime.mjs` validates the 54 operations against actual HTTP
responses and the canonical YAML, including required headers: 51 successful
operations on the password-only stand and rejection of the three new
email-confirmation operations there. The positive email flows are covered
by the isolated BDD E2E suite. It is independent
of the stateless Prism runner. The deliberate missing-currency build uses
`go build -overlay`; the same runtime check goes RED, then GREEN on the ordinary
binary. Original source hashes remain unchanged.

`tools/openapi/runtime-redis.mjs` performs an explicitly configured dedicated
container stop/start with the volume retained. See the Makefile target
`test-v2-redis-restart` for its required environment. It must never target a
shared Redis container or run alongside other checks using that instance.

Actual commands/results are recorded in [the implementation ledger](../weblab3plan.md)
and `artifacts/weblab3/`. Browser/TUI evidence is separate from HTTP tests;
none of these checks establishes the future NF load targets.
