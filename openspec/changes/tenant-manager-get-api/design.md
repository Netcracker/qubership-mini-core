# Design

## Context

See `proposal.md` - Why. Current state that shapes the approach:

- The service is a Go binary (`core-legacy-api-service`) on gofiber, configured through `configloader` property sources
  (environment, pod secrets, Consul) and exposing the config-server API plus probes. Its Helm chart ships a Deployment, a
  Service, a ServiceAccount and a PodMonitor; configuration arrives as environment variables.
- Nothing in the service reads Kubernetes objects today and there is no database of its own.
- The tenant-manager semantics that consumers depend on are narrow: three paths, their status codes, their media types,
  the matching order of `?dns=`, and five fields per tenant. Everything else those endpoints return is unread by
  consumers and is not modelled here.

## Goals / Non-Goals

**Goals:**

- Serve the three reads from a tenant list that the deployment supplies as a mounted ConfigMap.
- Keep the served list current without a restart, and keep serving when the file is missing or broken.
- Preserve the consumer-visible contract: paths, status codes, media types, `?dns=` matching order, nullability.
- Keep the change inside the existing service structure: one new package, route registration, chart, tests, docs.

**Non-Goals:**

- `objectId` in any form; `/watch`; tenant writes; `/name`, `/domainName`, `/namespace`, `/tenants/{id}/namespaces`,
  `/assets/{id}`; `services`, `routes`, `assets`, `admin`, `createWhen` and the other unread fields.
- Filtering by `search`, computing `services` from site-management, and the tenant validation rules that only matter at
  creation time (FQDN form, reserved names, password strength).
- Route-type registration with the gateway; the service registers no routes today and this change does not add any.
- Authentication: the service already runs with the dummy security middleware; tenant endpoints inherit it.

## Decisions

### D1. A file-backed snapshot in a new `tenant` package

`tenant` owns the model, the loader, the watcher and the handlers; `lib/runner.go` only wires it.

Alternatives rejected: reading the tenants from the Kubernetes API (needs RBAC on the ServiceAccount, a client-go
dependency and cluster access at start for data that a mount already delivers); storing them in Consul next to the
config-server properties (mixes per-deployment configuration into the property store and loses the "edit the ConfigMap"
workflow).

File format is a JSON array of objects; unknown keys are ignored so a richer file stays loadable. The path is
`/etc/tenants/tenants.json` by default.

### D2. Immutable snapshot behind an atomic pointer

A `Snapshot` holds the ordered slice of tenants plus indices by lower-cased `externalId` and by lower-cased
`name`/`domainName`. Loaders build a whole new `Snapshot` and publish it with `atomic.Pointer`; readers take the pointer
once per request. No lock is held during parsing, and a request never observes a half-applied file.

Alternatives rejected: `sync.RWMutex` around a mutable map (extra lock traffic, same guarantees); a `map[string]Tenant`
alone (loses the file order the list endpoint returns).

The list handler must allocate an empty, non-nil slice for an empty snapshot, otherwise Go marshals `null` instead of
`[]`.

### D3. Field model

All values are plain strings: every field of a served tenant is present in the JSON, and none is ever `null`. A field the
tenants file leaves out is served as an empty string, and `status` is the constant `ACTIVE`.

This deliberately differs from tenant-manager, which serialises `null` for a `domainName`, `namespace` or `externalId` it
does not have. The tenants file is written by the deployment, every endpoint returns the same shape, and a consumer can
then read a field without a null check. Empty and absent are indistinguishable on the wire, which is acceptable because
such a value is either given or not, and an empty `domainName` matches nothing.

The loader lower-cases `name` and `domainName` when it indexes them, mirroring tenant-manager's create path, so the
`?dns=` comparison is a plain lookup. Responses echo the values as written in the file.

A tenant with an empty `externalId` is a first-class entry: it appears in the list with an empty value, `?dns=` answers
`404` for it because there is no identifier to return, and the by-id path cannot reach it. An empty `externalId` is
neither a uniqueness key nor a requirement; only non-empty values must not repeat.

Alternatives rejected: emitting `objectId` equal to `externalId` to keep objectId-keyed consumers working - it would
present an identifier the system does not own; the scope explicitly excludes it.

### D4. Reload by watching the directory, with a periodic re-read

The watcher watches `filepath.Dir(path)`, not the file. Kubernetes updates a ConfigMap by replacing the `..data`
symlink inside the mount, so a watch on the file's inode goes silent after the first update. Any event in the directory
triggers a re-read, and a ticker at `tenant.reload.interval` (default `30s`) re-reads as a fallback for events the
fsnotify backend misses. A re-read is unconditional: the file is small, so reading and replacing the snapshot costs less
than deciding whether anything changed.

A failed read or parse keeps the previous snapshot, because nothing is published unless the whole file parsed. This is
also why an absent file at start is not fatal.

Alternatives rejected: polling only (staleness up to the interval for a change the operator expects to be quick, and the
requirement is explicit about watching); watching the file (misses the symlink swap); a kubelet-independent
informer-based watch (weight of D1's rejected option).

### D5. Configuration and chart shape

| Property | Env | Default | Meaning |
| --- | --- | --- | --- |
| `tenant.file` | `TENANT_FILE` | `/etc/tenants/tenants.json` | snapshot path |
| `tenant.reload.interval` | `TENANT_RELOAD_INTERVAL` | `30s` | fallback re-read period |

Both are documented with their defaults in `application.yaml` and read with `configloader.GetOrDefaultString`, so an
unset environment variable falls back to the same default. They are written as literal values rather than `${...}`
placeholders: this property source does not expand placeholders, and the environment source overrides the file anyway,
so a placeholder would leave its literal text as the value when the variable is unset.

The chart does not render the ConfigMap and exposes no values for the tenants: the `<SERVICE_NAME>-tenants` ConfigMap
belongs to the deployment that owns the tenant list. The chart only mounts it read-only at `/etc/tenants` and marks the
volume `optional: true`, so a deployment that provides no ConfigMap starts with an empty tenant list. Path and interval
stay at their `application.yaml` defaults; an operator can still override them with the `TENANT_FILE` and
`TENANT_RELOAD_INTERVAL` environment variables without a chart change.

Alternatives rejected: rendering the ConfigMap from a chart value (it turns the tenant list into a property of this
service's release, although the tenants belong to the deployment and outlive the service); a required ConfigMap (a
missing one leaves the pod in `ContainerCreating`, contradicting "the file is optional"); one ConfigMap key per tenant
(rewriting tenants means deleting keys, and the reload would be a directory-level churn).

### D6. Handlers answer like tenant-manager

- list: `200 application/json`, array of the five-field objects; `[]` for an empty snapshot. `search` and `routes` are
  read and ignored - every tenant is `ACTIVE`, so the only filter consumers send (`status=ACTIVE`) selects everything.
- by id: parse the path value as a UUID. Failure answers `400` with the literal body
  `{"errorMessage":"ObjectId = foobar is not valid"}` (built as a string so the byte layout, including the space after the
  colon, matches tenant-manager). A valid UUID with no match answers `404` with the literal body
  `Tenant with objectId = ... was not found`.
- by DNS: `200 text/plain;charset=UTF-8` with the bare `externalId`, no quotes and no newline; `404` with an empty body
  when `dns` is absent, empty, matches nothing, or matches a tenant whose `externalId` is null.

Two deliberate deviations, both body-identical: the `404` bodies go out as `text/plain` rather than tenant-manager's
`application/json` (it derives that content type from the resource annotation, the body is not JSON), and `404` for a
`?dns=` miss is sent with `SendStatus`, which writes no body at all.

Handlers use the existing response helpers in the `config` package (`ResponseOk`, `RespondWithJson`,
`RespondWithProperties`) where their behaviour fits, and the tenant logger for the diagnostics.

### D7. Wiring and shutdown

Routes are registered in `lib/runner.go` right after the probes, before the config-server routes whose two- and
three-segment patterns (`/:application/:profile`, `/:label/:nameAndProfiles.json`) share a prefix with nothing here but
must not be allowed to shadow anything later. The store starts with the service context and its watcher is stopped in a
new shutdown hook. Readiness is untouched: tenants are optional configuration, so their absence must not make the pod
unready - the same treatment the config-server defaults get.

## Risks / Trade-offs

- [The file is hand-authored, so it bypasses tenant-manager's creation-time validation (FQDN shape, reserved names).] ->
  Accepted: the loader enforces the one thing the endpoints depend on, a non-empty and unique `name`, and leaves the rest
  to the deployer. Documented in the README.
- [A tenant with an empty `externalId` is listed but unreachable by `?dns=` and by the by-id path.] -> Intended and
  documented: the API has no identifier to return for it. The list still describes it fully.
- [fsnotify in a container can coalesce or delay events.] -> The 30 s fallback re-read bounds staleness; failures keep
  the previous snapshot.
- [A consumer relying on `objectId` gets nothing.] -> Only site-management reads it, and it is out of scope by
  agreement; the field simply does not exist in this deployment. Recorded as an open question below so it is not
  silently forgotten.
- [Byte-exact error bodies lock in cosmetic details.] -> Cheap and harmless; if a future consumer needs structured
  errors, that is a spec change.
- [Lower-casing `name` and `domainName` on load means a file with upper-case values answers in lower case.] ->
  Deliberate: it keeps `?dns=` behaviour identical to tenant-manager, which lower-cases at create time.

## Migration Plan

- Deploy the chart with `TENANTS` set to the deployment's tenants; the endpoints become usable immediately.
- Rollback is a value change: the tenant data lives only in the ConfigMap, so removing the value (or the release) leaves
  no state behind.
- For a deployment that replaces tenant-manager, the consumers of the three endpoints need no change; the deployment
  must stop routing the other tenant-manager paths anywhere useful, which is outside this service.

## Open Questions

- Whether any deployment will need `objectId` after all. It would mean one more ConfigMap key per tenant and one more
  response field; no consumer in scope reads it.
- Whether `externalId` should be validated as a UUID at all. Today anything is accepted and served; a non-UUID value is
  simply unreachable through the by-id path, which parses its argument as a UUID like tenant-manager does.
