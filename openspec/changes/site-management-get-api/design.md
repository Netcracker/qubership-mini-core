# Design

## Context

The tenant-manager read API (`tenant` package) holds tenants as an atomic snapshot of `tenants.json`, kept current by a
directory watcher. Site-management derived its answers from cluster routes and services annotated with a tenant id, plus
a PostgreSQL scheme per tenant. Under deploy-time tenants an operator writes both; the service only has to report them.

## Goals / Non-Goals

**Goals:** answer the reads that callers make, from files, with the same shapes; add as little as possible.

**Non-Goals:** anything in the proposal's "not included" list.

## Decisions

### D1. One new package, one new file

`site` holds the routes model and loader (`routes.go`), the two settings (`config.go`) and the handlers
(`controller.go`). The only new data is `routes.json`; tenants come from the existing `tenant.Store` through its
`SnapshotSource` interface, so tenant identity has one source.

### D2. Read the routes file on every request

The file is a few kilobytes and the endpoints are not on a hot path, so each request reads and parses it. That removes a
second store and watcher, and a changed ConfigMap is served at once. The cost is that a malformed file answers `500` on
the endpoints that need it, where the tenants file keeps its last good snapshot. The error body names the file.

### D3. A route has an optional tenant

A route without `tenant` is general; a route with one belongs to that `externalId`. This is the annotation model of
site-management (`GENERAL` or a tenant id) reduced to one field. A tenant sees its own and the general routes, one per
service `id`, and its own wins, which is the priority rule site-management applied.

### D4. Hosts, URLs and ordering

URLs are `scheme://host/path/` with the trailing slash site-management produced. Lists keep file order, and hosts are
de-duplicated. Site-management iterated a map, so its order was never defined. Empty lists are `[]`, not `null`.

### D5. Status is not modelled

Every tenant is `ACTIVE`, so the "tenant is not active" answer of `annotated-routes` cannot occur. No scheme returns `active`.

### D6. The paths site-management served

Handlers are registered under `/api/v1`. The gateways publish them as `/api/v1/site-management/...` and rewrite the
prefix, as the site-management chart did, and a caller that uses the Service directly, such as a composite satellite
asking `site-management.<baseline>:8080` for the identity-provider route, sends `/api/v1/...` as is. A prefixed path
would break the second kind of caller. Several of these paths have three segments, like config-server's
`/:application/:profile/:label`, so they are registered before the config-server routes.

### D7. One flag gates both APIs

`DECLARATIVE_TENANT_ENABLED` is read as the property `declarative.tenant.enabled`, default `false`, and compared to
`true` ignoring case. With it off, `registerDeclarativeTenantAPIs` registers nothing and starts no watcher, so a
deployment that keeps the microservices behaves as before. The flag is not tied to a mesh type or a feature of the
tenants file.

### D8. Alias Services under the flag

The microservices are not installed with the flag on, but callers still address them by Service name: the gateway
routes, services in the namespace and composite satellites. The chart renders `site-management` and `tenant-manager`
Services, each selecting the `core-legacy-api` pods on port 8080, only with the flag on. With it off they would clash
with the Services of the microservice charts.

### D9. Gateway routes are chart resources

For the Istio mesh the chart renders the `HTTPRoute` resources the two microservice charts declared, backed by the alias
Services: `/api/v1/site-management` (rewritten to `/api/v1/`) on the public, private and internal gateways, and
`/api/v4/tenant-manager/manage` and `/registration` as in the tenant-manager chart, without them when `BASELINE_ORIGIN`
is set. Only the prefixes the service answers are routed.

The Core mesh keeps its routes in the control-plane, registered by the service through `route-registration`. This change
does not register them: the library addresses the microservice by its name, `core-legacy-api`, for which no Service
exists (the pods are behind `config-server` and the aliases), and `Register` blocks while the control-plane is
unreachable. A Core-mesh deployment registers the routes itself until a follow-up decides how.

### D10. No authorization

Every endpoint is `permitAll`, as in the tenant-manager read API. Site-management enforced `policies.conf` with an internal
Keycloak middleware; this service runs with the open-source dummy middleware and no verifier is available to it. Agreed
with the architect on 2026-12-01.

Cost: the endpoints that needed a token (`annotated-routes`, `identity-provider-route`, `openshift-routes`,
`public-services`) are now reachable without one, also through the public gateway. They return hosts, service names and
tenant ids that `trusted-hosts` and `routes` (both `permitAll` before) already return, and nothing in the API changes
state, so nothing new is disclosed or can be altered. No test or consumer in the descriptor asserts a `401` or `403`
from site-management. The decision depends on the API staying read-only; a write endpoint needs authorization first. If
a security review disagrees, the public gateway route can be limited to the paths that were `permitAll` without code
changes.

### D11. The route-scheme reads that are documented

`routes`, `routes/{tenantId}`, `routes/{tenantId}/site` and `search` are the read half of site-management's documented
public API and are exercised by its integration tests. They are derived from the same routes as the services lists, so they
add no data. `tenants/current/service/name` and its tenant-manager alias were answered as owned by the site-management
replacement; the name is derived (`tenant-` and the lower-case tenant name, at most 63 characters, as it was generated).

## Risks / Trade-offs

- [The routes file is written by hand or by an operator, so it can disagree with the cluster.] -> Accepted; it is the
  declared state, and `openshift-routes` reports it as such.
- [`public-services` is always empty and `openshift-routes` ignores its filters.] -> No caller reads them beyond the
  status; documented.
- [A deployment on the Core mesh gets the Services but no gateway routes.] -> Documented in the doc page; the routes
  are a follow-up.
- [Everything is reachable without a token, also through the public gateway.] -> Accepted (D10); read-only.
- [Every GET under `/api/v1/` answers from this API, ahead of a config-server application `api` with profile `v1`.] ->
  Accepted; the routes exist only with the flag on. A catch-all answers `404` for the endpoints not provided, because the
  config-server route `/:application/:profile/:label` would otherwise answer `GET /api/v1/routes` with `200` and an empty
  environment.
- [A satellite's `identity-provider-route` is no longer forwarded to a baseline.] -> Each cell's ConfigMap carries its
  own public gateway route.
