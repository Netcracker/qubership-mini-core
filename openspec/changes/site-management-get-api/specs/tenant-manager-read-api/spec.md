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

## MODIFIED Requirements

### Requirement: List all tenants

`GET /api/v4/tenant-manager/manage/tenants` SHALL answer `200` with a JSON array holding every tenant of the snapshot, and
`[]` when the snapshot is empty. Every element SHALL carry the tenant representation: `services` is filled for every
tenant, and `routes` is filled only when `routes=true` (otherwise `routes` is `[]`). The `search` query parameter SHALL
be accepted and SHALL NOT filter the response.

#### Scenario: Several tenants loaded

- **WHEN** the snapshot holds three tenants and the endpoint is called
- **THEN** the response is a JSON array with those three tenants

#### Scenario: Empty snapshot

- **WHEN** no tenant is loaded and the endpoint is called
- **THEN** the response is `200` with `[]`

#### Scenario: Search parameter supplied

- **WHEN** the endpoint is called with `search=status=ACTIVE`
- **THEN** every tenant of the snapshot is returned, unfiltered

### Requirement: Get one tenant by identifier

`GET /api/v4/tenant-manager/manage/tenants/{objectId}` SHALL match the path value against a tenant's `externalId`. The
response SHALL carry the tenant representation with both `services` and `routes` filled. A value that is not a UUID SHALL
answer `400` with the body `{"errorMessage":"ObjectId = <value> is not valid"}`. A UUID that matches no tenant, including a
tenant served without an `externalId`, SHALL answer `404` with the body
`Tenant with objectId = <value> was not found`.

#### Scenario: Known identifier

- **WHEN** the path value is the `externalId` of a loaded tenant
- **THEN** the response is `200` with that tenant

#### Scenario: Value is not a UUID

- **WHEN** the path value is `foobar`
- **THEN** the response is `400` with `{"errorMessage":"ObjectId = foobar is not valid"}`

#### Scenario: Unknown identifier

- **WHEN** the path value is a UUID that no loaded tenant carries
- **THEN** the response is `404` with `Tenant with objectId = <value> was not found`

### Requirement: Tenant representation

A returned tenant SHALL carry `externalId`, `name`, `namespace`, `status`, `services` and `routes`. `status` SHALL always
be `ACTIVE`. Every field SHALL be present in the JSON and SHALL never be `null`: a string the tenants file leaves out
SHALL be served as an empty string, and an empty service or route list SHALL be `[]`. The removed `domainName` field
SHALL NOT appear in the response.

#### Scenario: Tenant with every field set

- **WHEN** a tenant has `externalId`, `name` and `namespace`
- **THEN** all six fields appear with `status` equal to `ACTIVE`, `services` and `routes` as arrays, and no `domainName`

#### Scenario: Tenant without namespace

- **WHEN** a loaded tenant has no `namespace`
- **THEN** `namespace` appears as an empty string and the other fields keep their values

#### Scenario: Tenant without externalId

- **WHEN** a tenant is served without an `externalId`
- **THEN** `externalId` appears as an empty string and the remaining fields keep their values

#### Scenario: No null in the response

- **WHEN** any tenant is returned by the list or the by-id endpoint
- **THEN** the JSON carries no `null` and no field is omitted
