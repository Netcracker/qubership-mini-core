# Design

## Context

The tenant-manager read API (`tenant` package) holds tenants as an atomic snapshot of `tenants.json`, kept current by a
directory watcher. Site-management derived its answers from cluster routes and services annotated with a tenant id, plus
a PostgreSQL scheme per tenant. Under deploy-time tenants an operator writes both; the service only has to report them.

## Goals / Non-Goals

**Goals:** answer the reads that callers make, from files, with the same shapes; add as little as possible.

**Non-Goals:** anything in the proposal's "not included" list.

## Decisions

### D1. One new package tree, three layers

`site` holds the routes model (`model.go`) and the settings (`config.go`). The layers are separate packages:
`site/controller` is HTTP translation only, `site/service` holds the site-management rules and returns a `service.Error`,
and `site/repository` owns the data source. The controller holds only the service and imports no route model; it translates
path, query and header values and writes the result. The repository implements the service's `RouteRepository`, so routes
can come from the tenant-manager store once that store holds them; today it has only the tenants store, so the repository
reads `routes.json`. The only new data is `routes.json`; tenants come from the existing `tenant.Store` through the
service's `Tenants` interface, so tenant identity has one source. `lib/runner.go` wires the three layers explicitly.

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

### D6. Both paths are served, nothing is rewritten

The gateways publish the API as `/api/v1/site-management/...`, and direct callers (a composite satellite asking for the
identity-provider route, for example) send `/api/v1/...`. The service registers both prefixes and answers each path as it
is sent, so no gateway route rewrites a prefix. That is the shape the tenant-manager routes already use, and the Core mesh
route resource has no rewrite field. The specific routes are registered before the catch-alls and before the config-server
routes, because a catch-all or a three-segment config-server route would answer first otherwise.

### D7. One flag gates both APIs

`DECLARATIVE_TENANT_ENABLED` is read by the chart as a boolean and exported to the process as `declarative.tenant.enabled`.
With it off, `registerDeclarativeAPIs` registers nothing and starts no watcher. The flag is not tied to a mesh type.

### D8. Site-management owns one Service; tenant-manager owns the other

The chart renders the `site-management` Service here, as a ClusterIP on the baseline and an `ExternalName` stub on a satellite.
The `tenant-manager` Service and its stub belong to the tenant-manager change, and this change does not render them.

### D9. Gateway routes follow the tenant-manager chart

The Core mesh publishes routes as `Mesh` resources with `subKind: RouteConfiguration`, which core-operator reconciles; the
tenant-manager chart already uses this, so this change uses it too. The site-management resources are one per gateway,
separate from the tenant-manager resources. Each service publishes its own RouteConfiguration per gateway, so two services on
one gateway is the normal case, not a conflict. Istio gets one `HTTPRoute` with the same path rules. The earlier design that
registered the routes from the service (route-registration) is dropped: it addressed a Service that does not exist and blocked
without a control plane.

### D10.1. The tenant store is the tenant source

The site-management API reads tenants through the `ByExternalID` method of the tenant store, through the small
`Tenants` interface it declares. The store reads the tenants file at its fixed path. The earlier settings for that path and
the reload interval are gone, and nothing in this change configures them.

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

### D11. The route-scheme and service-name reads

`routes/{tenantId}` is the read half of site-management's documented public API and is derived from the same routes as the
services lists, so it adds no data. It is kept because the tenant-manager read API's activation path (`getAddresses`) would
call it once that path is ported. `tenants/current/service/name` and its tenant-manager alias are kept; the name is derived
(`tenant-` and the lower-case tenant name, at most 63 characters, as it was generated).

The other three reads were dropped: `routes` (all schemes), `routes/{tenantId}/site` and `search`. No descriptor,
BSS-graph, cloud-admin or tenant-manager caller uses them; the only references were site-management's own README,
integration tests and `policies.conf`. They now answer the same `404` not-provided body as any other path this API does not
serve.

### D12. The service id is part of the answer

The v2.13.1 service entry carried `id`, `name`, `url` and `description`. The first implementation dropped `id` and
`description` because no descriptor caller read them. Cloud-admin's Control Panel (`tenant-self-service-frontend`
`cp-header`) matches `id` against `service-portal` and `shopping-portal` to render the portal menu links, so `id` is now
returned by every services list. `description` stays out; no reader was found (2026-12-04).

## Risks / Trade-offs

- [The routes file is written by hand or by an operator, so it can disagree with the cluster.] -> Accepted; it is the
  declared state, and `openshift-routes` reports it as such.
- [`public-services` is always empty and `openshift-routes` ignores its filters.] -> No caller reads them beyond the
  status; documented.
- [Two RouteConfiguration resources on one gateway (tenant-manager and site-management).] -> Accepted as the normal case for
  services that share a gateway (D9); confirm with core-operator owners (task 5.4).
- [Everything is reachable without a token, also through the public gateway.] -> Accepted (D10); read-only.
- [Every GET under `/api/v1/` answers from this API, ahead of a config-server application `api` with profile `v1`.] ->
  Accepted; the routes exist only with the flag on. A catch-all answers `404` for the endpoints not provided, because the
  config-server route `/:application/:profile/:label` would otherwise answer `GET /api/v1/validate` with `200` and an empty
  environment.
- [A satellite's `identity-provider-route` is no longer forwarded to a baseline.] -> Each cell's ConfigMap carries its
  own public gateway route.
