# Spec Delta

## Purpose

The tenant-manager read API keeps its existing paths and gains the route data that site-management used to supply:
each tenant response carries its services and trusted hosts, read from mounted route configuration instead of
site-management. There are no site-management endpoints or Service.

## ADDED Requirements

### Requirement: Routes from the optional tenants file

The service SHALL read the top-level common `routes` array and each tenant's nested `routes` array from `tenants.json`
at `declarative.tenant.file` (default `/etc/tenants/tenants.json`) on every tenant response that needs it. The file
SHALL be optional; an absent file SHALL be empty configuration. A malformed file SHALL make the tenant read answer `500`
with `{"error": ...}`. A bare tenants array SHALL remain readable and may carry nested routes but no common routes.

#### Scenario: File absent

- **WHEN** the tenants file does not exist
- **THEN** every services and routes list is empty and the status is `200`

#### Scenario: Tenants file malformed

- **WHEN** the tenants file is not valid JSON
- **THEN** `GET /api/v4/tenant-manager/manage/tenants` answers `500` with an `error` body

#### Scenario: File replaced

- **WHEN** the tenants file changes between two requests
- **THEN** the second request is answered from the new content

### Requirement: Common hosts from an optional mounted file

The service SHALL read the common hosts at `tenant.common.file`, default
`/etc/tenant-manager-configs/common-external-routes.json`, on every tenant response that needs them. The file SHALL be
optional: an absent file SHALL be an empty list; a malformed file SHALL answer `500`. The old `site.common.file` key
SHALL remain accepted when the new key is absent.

#### Scenario: No common hosts

- **WHEN** the common-hosts file is absent
- **THEN** a tenant's `routes` list has no common external hosts

### Requirement: Route model

`tenants.json` SHALL hold a `tenants` array and an optional top-level `routes` array for common routes. A tenant entry
MAY carry its own `routes` array for routes belonging directly to that tenant; those routes need no tenant id. Each
route SHALL carry `id` and `host`; `name` SHALL default to `id`. A route without `id` or `host` SHALL be skipped with a
warning. The top-level `tenant` field SHALL remain accepted for compatibility with older flat files.

#### Scenario: Route without a name

- **WHEN** a route has an `id` and a `host` but no `name`
- **THEN** its service name is its `id`

#### Scenario: Tenant route nested in the tenant

- **WHEN** a tenant carries a route in its own `routes` array without a `tenant` field
- **THEN** that route belongs to the tenant and is visible only to it

#### Scenario: Route that cannot be served

- **WHEN** a route has no `id` or no `host`
- **THEN** it is left out of every answer and a warning is logged

### Requirement: A tenant sees its own routes and the general ones

A tenant SHALL see the top-level common routes followed by its own nested routes in their array order, one per service
`id`; when a tenant route and a common route share an `id`, the tenant route SHALL win.

#### Scenario: Tenant route overrides a general route

- **WHEN** a general and a tenant route share an `id`
- **THEN** the tenant's services list holds the tenant route once, in the position of the first one

#### Scenario: Another tenant's route

- **WHEN** a route belongs to a different tenant
- **THEN** it is not in the tenant's services list or hosts

### Requirement: Tenant responses carry services

The existing tenant list and single-tenant responses SHALL include `services` beside the existing tenant fields.
`services` SHALL be a list of `{id, name, url}` with a trailing slash on every URL; the scheme SHALL be the first
`X-Forwarded-Proto` value, else `cloud.protocol`, default `https`. Empty lists SHALL be `[]`, never `null`.

#### Scenario: Service id is returned

- **WHEN** a tenant sees a route whose `id` is `service-portal`
- **THEN** the service entry's `id` is `service-portal`

#### Scenario: No services

- **WHEN** the tenant sees no routes
- **THEN** the `services` list is `[]`

### Requirement: Tenant responses carry routes

The existing tenant list and single-tenant responses SHALL include `routes` beside the existing tenant fields. The list
read SHALL fill it only when `routes=true`; the single-tenant read SHALL always fill it. `routes` SHALL contain the
tenant's own hosts, the general hosts and the common external hosts, without duplicates.

#### Scenario: List with routes

- **WHEN** `GET /api/v4/tenant-manager/manage/tenants?routes=true` is called
- **THEN** each tenant carries its trusted hosts

#### Scenario: List without routes

- **WHEN** the list is called without `routes=true`
- **THEN** each tenant carries an empty `routes` list

#### Scenario: Single tenant

- **WHEN** `GET /api/v4/tenant-manager/manage/tenants/{objectId}` is called
- **THEN** the tenant carries its trusted hosts

### Requirement: No site-management API or Service

The service SHALL NOT serve any site-management read under `/api/v1` or `/api/v1/site-management`, SHALL answer those
paths with `404`, and the chart SHALL NOT render a `site-management` Service, `HTTPRoute` or `Mesh` resource. The route
data SHALL be served only inside the existing `/api/v4/tenant-manager` responses.

#### Scenario: Legacy site-management path

- **WHEN** a client calls `GET /api/v1/trusted-hosts` or `GET /api/v1/site-management/openshift-routes`
- **THEN** the status is `404`

#### Scenario: Chart render

- **WHEN** the chart is rendered with `DECLARATIVE_TENANT_ENABLED=true`
- **THEN** no resource named or backed by `site-management` is rendered

### Requirement: The API exists only under the declarative flag

The service SHALL register the existing tenant-manager reads and start the tenant watcher only when
`declarative.tenant.enabled` is `true`, which the chart sets from `DECLARATIVE_TENANT_ENABLED`. Otherwise it SHALL
register none of them.

#### Scenario: Flag absent

- **WHEN** `DECLARATIVE_TENANT_ENABLED` is not set
- **THEN** every tenant-manager path answers `404`

#### Scenario: Flag false

- **WHEN** `DECLARATIVE_TENANT_ENABLED` is `false`
- **THEN** every tenant-manager path answers `404`

#### Scenario: Flag true

- **WHEN** `DECLARATIVE_TENANT_ENABLED` is `true`
- **THEN** the tenant list and detail reads answer

### Requirement: Gateway routes stay unchanged

With the flag true and no `BASELINE_ORIGIN` the chart SHALL publish the tenant-manager API through the selected mesh
mechanism as before: `Mesh` `RouteConfiguration` resources for `Core`, `HTTPRoute` resources for `Istio`. A satellite
SHALL publish no route.

#### Scenario: Istio

- **WHEN** the flag is true, the mesh is `Istio` and there is no `BASELINE_ORIGIN`
- **THEN** the tenant-manager `HTTPRoute` resources are rendered unchanged

#### Scenario: Core mesh

- **WHEN** the flag is true, the mesh is `Core` and there is no `BASELINE_ORIGIN`
- **THEN** the tenant-manager `RouteConfiguration` resources are rendered unchanged

#### Scenario: Satellite publishes no route

- **WHEN** the flag is true and `BASELINE_ORIGIN` is set
- **THEN** no `HTTPRoute` and no `Mesh` resource for tenant-manager is rendered
