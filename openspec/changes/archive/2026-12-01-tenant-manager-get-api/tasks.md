# Tasks

## 1. Tenant model and loader

- [x] 1.1 Add `tenant/model.go` with the `Tenant` type (`externalId`, `name`, `domainName`, `namespace` and a constant
      `ACTIVE` status) and its JSON shape; verify with a unit test that marshalling a tenant with no `externalId`,
      `domainName` or `namespace` yields exactly five string keys, empty for those three, and no `objectId` or `null`.
- [x] 1.2 Add `tenant/loader.go` that parses a JSON array from a path into tenants, serving every entry as written - no
      validation, filtering or reordering; verify with tests for a valid file, for entries without `name` or `externalId`
      being kept, for repeated entries being kept, for an absent file and for malformed JSON.

## 2. Snapshot store and file watcher

- [x] 2.1 Add `tenant/store.go` with a package-private immutable snapshot (ordered tenants plus indices by `externalId`
      and by `name`/`domainName`) published through `atomic.Pointer`, exposing list, by-external-id and by-DNS methods on
      the store; verify with table-driven tests that the indices find the tenants and that a snapshot swapped between two
      lookups is either fully old or fully new.
- [x] 2.2 Make the store keep the last good snapshot when a load fails, so an unreadable or malformed file never empties
      the served list; verify with a test that loads a valid file, then points the store at broken content and asserts the
      tenants are unchanged.
- [x] 2.3 Add `tenant/watcher.go`: fsnotify on `filepath.Dir` of the file, a re-read on every event, and a stop when the
      context is cancelled; promote `github.com/fsnotify/fsnotify` to a direct dependency in `go.mod`; verify with a test
      that rewrites a file in a temp directory and observes the new tenant within the test timeout, and with
      `go build ./...` and `go test ./...` resolving the module as it stands.
      (`go mod tidy` is not used as the check: it also deletes sums this change does not touch.)
- [x] 2.4 Keep the tenants path as a constant in the package rather than a property: the chart mounts one path and renders
      no values for the tenants, so a `tenant.file` property would only add a way to point the service at a file the
      deployment does not mount.

## 3. HTTP endpoints and wiring

- [x] 3.1 Add `tenant/controller.go` with the list handler on `/api/v4/tenant-manager/manage/tenants`: `200` with a JSON
      array of every tenant, `[]` (not `null`) for an empty snapshot, `search` and `routes` accepted and ignored; verify
      with controller tests asserting the status, the body and that `search=status=ACTIVE` does not filter.
- [x] 3.2 Add the by-id handler on `/api/v4/tenant-manager/manage/tenants/:objectId`: UUID parse failure answers `400`
      with the exact tenant-manager body, a UUID matching no `externalId` answers `404` with the exact message, a match
      answers `200` with the tenant; verify with controller tests for all three outcomes.
- [x] 3.3 Add the DNS handler on `/api/v4/tenant-manager/registration/tenants`: `200 text/plain;charset=UTF-8` with the
      bare `externalId` on a case-insensitive `name` or `domainName` match, `404` with an empty body on no match, on a
      match whose tenant has no `externalId`, on an empty `dns` and on a missing `dns`; verify with controller tests
      including the response content type and the absence of a trailing newline.
- [x] 3.4 Register the routes in `lib/runner.go` under one `app.Group("/api/v4/tenant-manager")`, and start/stop the
      store with the service context (no readiness dependency); annotate the handlers for swaggo; verify by running the
      service with a tenants file and curling every path, and by regenerating the swagger output and seeing those paths
      in `docs/swagger.json` (run swag from the module root with `--generalInfo cmd/core-legacy-api-service/server.go`:
      the `//go:generate` line in `server.go` still points at a path that the monorepo layout removed).
- [x] 3.5 Document the endpoints, the tenants file format, the reload behaviour and the field contract in
      `core-legacy-api/docs/07-tenant-manager-read-api.md` and link it from the README table; verify that every request
      and response sample in the page matches a `curl` against the running service.

## 4. Deployment

- [x] 4.1 Mount the `<SERVICE_NAME>-tenants` ConfigMap that the deployment provides read-only at `/etc/tenants` with
      `optional: true` in `templates/deployment.yaml`, without rendering the ConfigMap or adding chart values for it;
      verify with `helm template` that the volume is optional, that the mount is present and that the chart renders no
      tenant content.
- [x] 4.2 Document the mount and the fixed path in the README and in
      `core-legacy-api/docs/07-tenant-manager-read-api.md`; verify with `helm lint` and by confirming the documented path
      matches the mount path in the rendered Deployment.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-get-api` once the review is satisfied.

## Review fixes

- [x] 5.1 Answer the `400` of `GET /manage/tenants/{objectId}` from a struct through `c.JSON` instead of a hand-built
      string, so a path value cannot produce invalid JSON; the body stays
      `{"errorMessage":"ObjectId = <value> is not valid"}`
- [x] 5.2 Return a copy from `Store.List`, so no caller can mutate the snapshot the store serves
- [x] 5.3 Do not index an empty `name` in the DNS lookup, which would otherwise add a `""` key that matches nothing
- [x] 5.4 Say in the doc and in the DNS requirement that a repeated `name` or `domainName` is served as written and
      answered with the last entry, as a repeated `externalId` already is
