# Design

## Context

The tenant-manager read API (`tenant/tenantservice`) holds tenants as an atomic snapshot of `tenants.json`, kept current
by the file watcher in `tenant/repository`. Site-management derived `services` and `routes` from cluster routes and
returned them to tenant-manager, which put them into its tenant responses. Under deploy-time tenants an operator declares
the routes, so the mini-core tenant-manager read API can read them from mounted files and fill the same response fields
itself.

## Goals / Non-Goals

**Goals:** keep every existing tenant-manager REST path unchanged, fill the existing `services` and `routes` fields, and
remove the separate site-management API. Add no second Service.

**Non-Goals:** new tenant-manager endpoints, the writes that site-management offered, a tenant-manager operator,
authorization, multiple sites per tenant, cluster discovery.

## Decisions

### D1. Only the response content changes

The tenant-manager paths, query parameters, status codes and watch stream stay as they were. `services` and `routes`
are already part of the tenant-manager tenant representation; the mini-core replacement fills them from the mounted
configuration instead of calling site-management. There are no new `/routes`, `/services`,
`/identity-provider-route`, `/current/services` or service-name endpoints.

### D2. Route rules and source are separate

The route model lives in `tenant/routes`, the rules in `tenant/routes/service`, and the file source in
`tenant/routes/repository`. The `tenant` controller only translates HTTP and maps the response. A future tenant-manager
store can replace the file repository without changing the controller or API.

### D3. Files are read on every tenant response

`tenants.json` and `common-external-routes.json` are small and the reads are not on a hot path. Reading them on each
request removes a second watcher and serves a changed ConfigMap immediately. `tenants.json` holds the `tenants` array,
an optional top-level `routes` array for common routes, and optional `routes` arrays inside tenants for routes owned by
that tenant; there is no separate route file. An absent file is empty; a malformed file answers `500` for the
list/detail read. `application.yaml` uses `declarative.tenant.file` and `tenant.common.file`; the old
`site.common.file` property remains accepted for the common hosts.

### D4. Route ownership and ordering

A route inside a tenant's `routes` array belongs to that tenant without repeating its `externalId`; the repository
assigns the owner while flattening. Top-level routes are common and visible to every tenant. The older top-level
`tenant` field remains accepted for compatibility. A tenant sees the common routes followed by its own nested routes in
their array order, one per service `id`; the tenant route wins on a duplicate. `routes` on the tenant response also
includes the common external hosts. Services are `{id, name, url}`; the URL is `scheme://host/path/`, the scheme from
the first `X-Forwarded-Proto` value else `cloud.protocol`. Empty lists are `[]`.

### D5. List and detail behavior

The list reads the common routes and each tenant's nested routes from `tenants.json` and fills `services` for every
tenant; `routes=true` also fills `routes`. The single-tenant read fills both. This mirrors what tenant-manager did when
it called site-management. The existing `search` parameter remains ignored, as in the mini-core read API.

### D6. No site-management endpoint or Service

No site-management handler is registered. A small guard under `/api/v1` answers `404` so old paths cannot fall through
to a config-server application. The chart no longer renders the site-management Service, `HTTPRoute` or `Mesh`
resources. The tenant-manager routes are unchanged.

### D7. One flag

`DECLARATIVE_TENANT_ENABLED` still gates the tenant-manager reads and watcher. With it off, no tenant route is registered
and no tenant file is read.

## Risks / Trade-offs

- [A malformed tenants file affects the tenant list and detail, not only a separate route read.] -> Accepted: route data
  is part of those responses, and the error names the file.
- [The route repository is file-backed until a tenant-manager store holds routes.] -> The repository interface keeps that
  swap local.
- [The old site-management paths disappear at once.] -> That is the point of the change; Cloud Core and Cloud-Admin read
  the existing tenant-manager responses instead.
