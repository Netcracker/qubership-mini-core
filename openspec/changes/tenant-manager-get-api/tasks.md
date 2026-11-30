# Tasks

## 1. Tenant model and loader

- [ ] 1.1 Add `tenant/model.go` with the `Tenant` type (`externalId`, `name`, `domainName`, `namespace` and a constant
      `ACTIVE` status) and its JSON shape; verify with a unit test that marshalling a tenant with empty `externalId`,
      `domainName` and `namespace` yields exactly five keys with `null` for those three and no `objectId`.
- [ ] 1.2 Add `tenant/loader.go` that parses a JSON array from a path, lower-cases `name` and `domainName`, and drops
      entries with an empty `name`, a repeated non-empty `externalId`, or a `name`/`domainName` that collides
      case-insensitively with an earlier entry, logging one warning per dropped entry; verify with tests for each exclusion
      rule, for a valid file, for an entry without `externalId` being kept, for an absent file and for malformed JSON.

## 2. Snapshot store and file watcher

- [ ] 2.1 Add `tenant/store.go` with an immutable `Snapshot` (ordered tenants plus indices by `externalId` and by
      `name`/`domainName`) published through `atomic.Pointer`, exposing list, by-external-id and by-DNS lookups; verify
      with table-driven tests that the indices find the tenants and that a snapshot swapped between two lookups is either
      fully old or fully new.
- [ ] 2.2 Make the store keep the last good snapshot when a load fails, so an unreadable or malformed file never empties
      the served list; verify with a test that loads a valid file, then points the store at broken content and asserts the
      tenants are unchanged.
- [ ] 2.3 Add `tenant/watcher.go`: fsnotify on `filepath.Dir` of the file, 200 ms debounce, content hash to skip no-op
      events, a ticker at the configured interval, and clean stop on context cancellation; promote
      `github.com/fsnotify/fsnotify` to a direct dependency in `go.mod`; verify with a test that rewrites a file in a temp
      directory and observes the new tenant within the test timeout, and with `go mod tidy` producing no diff.
- [ ] 2.4 Read `tenant.file` and `tenant.reload.interval` through `configloader.GetOrDefaultString` with the documented
      defaults and add both defaults to `application.yaml`; verify with a test that sets the two environment variables
      and asserts the resolved values, and that the defaults apply when they are unset.

## 3. HTTP endpoints and wiring

- [ ] 3.1 Add `tenant/controller.go` with the list handler on `/api/v4/tenant-manager/manage/tenants`: `200` with a JSON
      array of every tenant, `[]` (not `null`) for an empty snapshot, `search` and `routes` accepted and ignored; verify
      with controller tests asserting the status, the body and that `search=status=ACTIVE` does not filter.
- [ ] 3.2 Add the by-id handler on `/api/v4/tenant-manager/manage/tenants/:objectId`: UUID parse failure answers `400`
      with the exact tenant-manager body, a UUID matching no `externalId` answers `404` with the exact message, a match
      answers `200` with the tenant; verify with controller tests for all three outcomes.
- [ ] 3.3 Add the DNS handler on `/api/v4/tenant-manager/registration/tenants`: `200 text/plain;charset=UTF-8` with the
      bare `externalId` on a case-insensitive `name` or `domainName` match, `404` with an empty body on no match, on a
      match whose tenant has no `externalId`, on an empty `dns` and on a missing `dns`; verify with controller tests
      including the response content type and the absence of a trailing newline.
- [ ] 3.4 Register the three routes and start/stop the store in `lib/runner.go` (start with the service context, stop in a
      shutdown hook, no readiness dependency) and annotate the handlers for swaggo; verify by running the service with a
      tenants file and curling all three paths, and by regenerating the swagger output with `go generate` and seeing the
      three paths in `docs/swagger.json`.
- [ ] 3.5 Document the endpoints, the tenants file format, the reload behaviour and the field contract in
      `core-legacy-api/docs/07-tenant-manager-read-api.md` and link it from the README table; verify that every request
      and response sample in the page matches a `curl` against the running service.

## 4. Deployment

- [ ] 4.1 Add `templates/configmap.yaml` rendering `<SERVICE_NAME>-tenants` from a `TENANTS` array value
      (`toPrettyJson`, default `[]`) and mount it read-only at `/etc/tenants` with `optional: true` in
      `templates/deployment.yaml`, together with `TENANT_FILE` and `TENANT_RELOAD_INTERVAL`; verify with `helm template`
      that the ConfigMap holds `tenants.json`, that the volume is optional and that the environment variables are rendered.
- [ ] 4.2 Add `TENANTS`, `TENANT_FILE` and `TENANT_RELOAD_INTERVAL` to `values.yaml` and `values.schema.json` (array of
      objects with the four tenant keys, `name` required and the other three nullable) and document them in the README
      deployment parameter tables; verify with `helm lint` and a `helm template` run using two sample tenants, and by
      confirming the schema rejects a tenant without `name`.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-get-api` once the review is satisfied.
