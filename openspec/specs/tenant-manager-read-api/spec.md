# tenant-manager-read-api Specification

## Purpose

Answers the read-only tenant-manager lookups that Cloud Core and BSS consumers perform, from a tenant list supplied as
mounted configuration instead of a tenant-manager database.

## Requirements

### Requirement: domainName is deprecated and rejected

The removed `domainName` field SHALL NOT be accepted. A tenants file entry that contains a `domainName` key, even with an
empty value, SHALL be treated as malformed with the error `domainName is deprecated and no longer supported`, so it never
replaces the served tenant snapshot and route reads answer `500`.

#### Scenario: Tenants file carries domainName

- **WHEN** a loaded tenants file contains a tenant entry with `domainName`
- **THEN** the file is rejected with `domainName is deprecated and no longer supported`
- **AND** the route reads answer `500` instead of serving the entry without the field

### Requirement: Tenant snapshot from an optional mounted file

On start the service SHALL load the tenant snapshot from the JSON file at the configured path, `/etc/tenants/tenants.json`
by default. The file is optional: when it is absent, the service SHALL start with an empty snapshot and log the empty
reload at info level. When the file exists but cannot be read or parsed, startup SHALL fail rather than serve a tenant
list the file contradicts. After startup, a file that cannot be parsed SHALL NOT replace the last successfully loaded
snapshot; an error is logged. Registration lookups and `/watch` keep serving that snapshot, while list and single-tenant
reads load routes from the file on every request and answer `500`.

#### Scenario: Tenants file present

- **WHEN** the service starts and the file holds valid tenant JSON, either the canonical object or the legacy bare array
- **THEN** those tenants are served by the tenant endpoints

#### Scenario: Tenants file absent

- **WHEN** the service starts and the file does not exist
- **THEN** the service starts normally with an empty snapshot and logs the empty reload at info level

#### Scenario: Tenants file malformed at start

- **WHEN** the file exists but cannot be read or does not contain valid tenant JSON
- **THEN** startup fails with an error and the service does not serve an empty or partial tenant list

#### Scenario: Tenants file malformed on reload

- **WHEN** the file is replaced with content that cannot be parsed
- **THEN** the last successfully loaded snapshot is kept, an error is logged, and list/detail reads answer `500`

### Requirement: Entries are served as written

Every accepted tenant entry of the tenants file SHALL be served, in file order, with no validation, filtering or
reordering: an entry without a `name`, without a `tenantId`, or repeating a value of another entry SHALL still be
served. The entry's `tenantId` SHALL be served as the response field `externalId`, preserving the existing
tenant-manager contract. A lookup SHALL answer with the first entry that carries the requested value.

#### Scenario: Entry without name

- **WHEN** an entry has no `name` or an empty one
- **THEN** that entry is served with an empty `name`

#### Scenario: Entry without tenantId

- **WHEN** an entry has no `tenantId` or an empty one
- **THEN** that entry is served with an empty `externalId`

#### Scenario: Duplicate tenantId

- **WHEN** two entries carry the same non-empty `tenantId`
- **THEN** both are served with that value as `externalId` and the by-id lookup answers with the first of them

### Requirement: Snapshot follows file changes without restart

The service SHALL re-read the tenants file when the directory it lives in reports a change, and SHALL replace the served
snapshot atomically so that concurrent requests see either the old or the new snapshot.

#### Scenario: Tenant added to the file

- **WHEN** an entry is added to the mounted file
- **THEN** a subsequent list request includes it without restarting the service

#### Scenario: Tenant removed from the file

- **WHEN** an entry is removed from the mounted file
- **THEN** a subsequent list request no longer includes it

#### Scenario: Failure during reload

- **WHEN** a change makes the file unreadable or malformed
- **THEN** the tenant snapshot keeps the last successfully loaded snapshot, registration lookups keep answering from
  it, and list/detail reads that read route data directly from the file answer `500`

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

### Requirement: Resolve a tenant by DNS name

`GET /api/v4/tenant-manager/registration/tenants?dns={dns}` SHALL answer `200` with `text/plain;charset=UTF-8` holding the
bare `externalId` of the tenant whose `name` equals the parameter ignoring case. The body SHALL carry no quotes and no
trailing newline. When nothing matches, when the matched tenant's `externalId` is empty, or when `dns` is absent or
empty, the endpoint SHALL answer `404` with an empty body.

#### Scenario: Match on name

- **WHEN** `dns` equals a loaded tenant's `name`
- **THEN** the response is `200 text/plain` with that tenant's `externalId`

#### Scenario: Match ignores case

- **WHEN** `dns` differs from a loaded tenant's `name` only by letter case
- **THEN** the response is that tenant's `externalId`

#### Scenario: No match

- **WHEN** `dns` equals no loaded tenant's `name`
- **THEN** the response is `404` with an empty body

#### Scenario: Matched tenant has no externalId

- **WHEN** `dns` matches a tenant whose `externalId` is empty
- **THEN** the response is `404` with an empty body

#### Scenario: Duplicate name in the file

- **WHEN** two loaded tenants carry the same `name` and `dns` equals it
- **THEN** the response is `200` with the `externalId` of the first of them in file order
- **AND** the tenant list still shows both entries, because duplicates are served as written rather than rejected or
  deduplicated

#### Scenario: Parameter omitted

- **WHEN** the endpoint is called without `dns`
- **THEN** the response is `404` with an empty body

### Requirement: Tenant representation

A returned tenant SHALL carry `externalId` (the entry's `tenantId`), `name`, `namespace`, `status`, `services` and
`routes`. `status` SHALL always be `ACTIVE`. Every field SHALL be present in the JSON and SHALL never be `null`: a string the tenants file leaves out
SHALL be served as an empty string, and an empty service or route list SHALL be `[]`. The removed `domainName` field
SHALL NOT appear in the response.

#### Scenario: Tenant with every field set

- **WHEN** a tenants file entry has `tenantId`, `name` and `namespace`
- **THEN** all six fields appear with `externalId` equal to the entry's `tenantId`, `status` equal to `ACTIVE`, `services`
  and `routes` as arrays, and no `domainName`

#### Scenario: Tenant without namespace

- **WHEN** a loaded tenant has no `namespace`
- **THEN** `namespace` appears as an empty string and the other fields keep their values

#### Scenario: Tenant without tenantId

- **WHEN** a tenants file entry has no `tenantId`
- **THEN** `externalId` appears as an empty string and the remaining fields keep their values

#### Scenario: No null in the response

- **WHEN** any tenant is returned by the list or the by-id endpoint
- **THEN** the JSON carries no `null` and no field is omitted

### Requirement: Resolve a tenant name by externalId

The service SHALL answer `GET /api/v4/tenant-manager/registration/tenants/{id}/name` with the `name` of the tenant whose
`externalId` equals `id`, compared as a string ignoring case. A `200` SHALL carry
`Content-Type: application/json;charset=UTF-8` and the `name` itself as the body: no quotes, no newline, no JSON encoding.
No other tenant field SHALL be served by this path.

#### Scenario: Tenant found

- **WHEN** a client requests the path with an `id` that equals a loaded tenant's `externalId`
- **THEN** the answer is `200`, `application/json;charset=UTF-8`, with the tenant's `name` as the raw body

#### Scenario: Identifier in another letter case

- **WHEN** `id` equals a loaded tenant's `externalId` but with upper-case hex digits
- **THEN** the answer is `200` with the same `name` as for the lower-case form

#### Scenario: Name is not JSON-encoded

- **WHEN** the matched tenant's `name` is `default`
- **THEN** the body is `default`, not `"default"`, and carries no trailing newline

### Requirement: Answers for a name that cannot be resolved

The service SHALL answer `404` with `Content-Type: application/json;charset=UTF-8` and the body
`There is no tenant with such id` when no tenant has the requested `externalId`, including when `id` is not a UUID, and
when the snapshot is empty. The endpoint SHALL exist without a tenants file.

#### Scenario: Unknown identifier

- **WHEN** `id` is a UUID that matches no loaded tenant's `externalId`
- **THEN** the answer is `404` with the body `There is no tenant with such id`

#### Scenario: Malformed identifier

- **WHEN** `id` is not a UUID
- **THEN** the answer is `404` with the body `There is no tenant with such id`

#### Scenario: UUID without hyphens

- **WHEN** `id` is the same UUID as a loaded tenant's `externalId` but written without hyphens
- **THEN** the answer is `404` with the body `There is no tenant with such id`, because matching is literal ignoring
  case

#### Scenario: Tenant without externalId

- **WHEN** the loaded tenant has no `externalId`
- **THEN** every `id` answers `404` with the body `There is no tenant with such id`

#### Scenario: Empty snapshot

- **WHEN** no tenants file was loaded
- **THEN** the answer is `404` with the body `There is no tenant with such id`

### Requirement: identity-provider reads the tenant name

identity-provider SHALL be able to resolve a realm's tenant name through this path on the internal gateway, and the read
API SHALL treat it as a consumer: the path is served, routed and documented, and a change to it needs identity-provider's
call site in `TenantCacheHolder.getTenantNameFromTenantManager` checked.

#### Scenario: IDP startup

- **WHEN** identity-provider runs `PrepareTenantsCache` and requests the name of a realm that is an active tenant's
  `externalId`
- **THEN** it receives `200` with that tenant's `name` and caches it under the realm id

#### Scenario: IDP and a realm that is not a tenant

- **WHEN** identity-provider requests the name of a realm that matches no loaded tenant
- **THEN** it receives `404`, logs the error and keeps no cache entry for that realm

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

#### Scenario: Object without tenants key

- **WHEN** the tenants file is a JSON object without a `tenants` key
- **THEN** it is malformed and the tenant reads answer `500`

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
