# Spec Delta

## Purpose

Answers the read-only site-management requests that Cloud Core callers still make, from the tenant snapshot and a routes
file supplied as mounted configuration instead of cluster routes and a site-management database.

## ADDED Requirements

### Requirement: Routes from an optional mounted file

The service SHALL read the routes file at the configured path, `/etc/tenants/routes.json` by default, on every request
that needs it. The file holds `routes` (each with `id`, `host`, and optionally `name`, `path` and `tenant`) and
`commonHosts`. An absent file SHALL be an empty configuration. A file that cannot be parsed SHALL make the
endpoints that need it answer `500` with `{"error": ...}`.

#### Scenario: File absent

- **WHEN** the routes file does not exist
- **THEN** every list is empty and the status is `200`

#### Scenario: File malformed

- **WHEN** the routes file is not valid JSON
- **THEN** `GET /trusted-hosts` answers `500` with an `error` body

#### Scenario: File replaced

- **WHEN** the routes file changes between two requests
- **THEN** the second request is answered from the new content

### Requirement: Unserviceable routes are skipped

A route without `id` or `host` SHALL be skipped with a warning, and a route without `name` SHALL be named by its `id`.

#### Scenario: Route that cannot be served

- **WHEN** a route has no `id` or no `host`
- **THEN** it is left out of every answer and a warning is logged

#### Scenario: Route without a name

- **WHEN** a route has an `id` and a `host` but no `name`
- **THEN** its `name` in a services list is its `id`

### Requirement: A tenant sees its own routes and the general ones

A route with a `tenant` SHALL belong to the tenant with that `externalId`, compared ignoring case. A route without one
SHALL be general. A tenant SHALL see its own and the general routes in file order, one per `id`, and when a tenant route
and a general route share an `id` the tenant route SHALL be the one seen. A request without a tenant SHALL see the
general routes only.

#### Scenario: Tenant route overrides a general route

- **WHEN** a general and a tenant route share an `id`
- **THEN** the tenant's services list holds the tenant route once, in the position of the first one

#### Scenario: Another tenant's route

- **WHEN** a route belongs to a different tenant
- **THEN** it is not in the tenant's services list or hosts

### Requirement: Trusted hosts of all tenants

`GET /api/v1/trusted-hosts` SHALL answer `200` with `{"cloud-common": [...]}`: the hosts of the general routes followed by
`commonHosts`, without repeats. It SHALL NOT carry a per-tenant list, because no caller reads one.

#### Scenario: Common hosts

- **WHEN** a general route and a common host exist
- **THEN** `cloud-common` lists the general host and the common host

#### Scenario: No per-tenant list

- **WHEN** tenants and their routes exist
- **THEN** the answer has no `tenants` key

### Requirement: Trusted hosts of one tenant

`GET /api/v1/trusted-hosts/{tenantId}` SHALL answer `200` with `{"routes": [...]}`: the
tenant's own hosts followed by the general route hosts, without `commonHosts`. An unknown tenant SHALL answer `500` with
`{"error": "Tenant <id> is not present in database"}`.

#### Scenario: Tenant and general hosts

- **WHEN** a tenant has its own route and a general route exists
- **THEN** the tenant's host comes first, followed by the general host

#### Scenario: Unknown tenant

- **WHEN** `trusted-hosts/{tenantId}` names no tenant
- **THEN** the status is `500` with the error body

### Requirement: Services of a tenant

`GET /api/v1/annotated-routes?tenantId=` SHALL answer `200` with the tenant's services as
`{name, url}`, where `url` is `scheme://host/path/` and the scheme is the `async` query parameter,
else the configured default. A list with no services SHALL be `[]`.

#### Scenario: Scheme from async

- **WHEN** a request carries `async=http` and `protocol=https`
- **THEN** the URLs start with `http://`

#### Scenario: Route without a path

- **WHEN** a route has no path
- **THEN** its URL is `scheme://host/`

#### Scenario: No services

- **WHEN** the tenant sees no routes
- **THEN** the answer is `[]`

### Requirement: Missing and unknown tenants in the services list

A missing `tenantId` SHALL answer `400` with `{"error": "No tenantId specified"}`. An unknown tenant SHALL answer `404`
with `{"error": "Tenant <id> is not present in database"}`, unless `ignoreMissing` is `true`, in which case the general
services are returned.

#### Scenario: Missing tenant parameter

- **WHEN** `tenantId` is absent
- **THEN** the status is `400`

#### Scenario: Unknown tenant ignored

- **WHEN** the tenant is unknown and `ignoreMissing=true`
- **THEN** the general services are returned with status `200`

### Requirement: Identity-provider route

`GET /api/v1/identity-provider-route` SHALL take the parameters and answer the errors of
`annotated-routes`, and on success answer `200` with one entry whose `name` is `Identity Provider` and whose `url` is the URL of the service
`public-gateway-service`, or empty when the tenant has none.

#### Scenario: Public gateway present

- **WHEN** the tenant sees a `public-gateway-service` route
- **THEN** the entry's `url` is that service's URL

#### Scenario: Public gateway absent

- **WHEN** the tenant sees no `public-gateway-service` route
- **THEN** the entry's `url` is empty

### Requirement: Services of the current tenant

`GET /api/v1/tenants/current/services` SHALL serve the tenant named by the `Tenant` header, or the
general services without it, with the scheme of the first `X-Forwarded-Proto` value, else the configured default. An
unknown tenant SHALL answer `500` with the message as plain text.

#### Scenario: Forwarded scheme

- **WHEN** `X-Forwarded-Proto` is `HTTP, https`
- **THEN** the URLs start with `http://`

#### Scenario: No tenant header

- **WHEN** the `Tenant` header is absent
- **THEN** only the general services are returned

#### Scenario: Unknown tenant

- **WHEN** the `Tenant` header names no tenant
- **THEN** the status is `500` with a plain text body

### Requirement: Route scheme of a tenant

`GET /api/v1/routes/{tenantId}` SHALL answer `200` with the tenant's route scheme: its `tenantId` and `sites`, holding the single site `default` that maps each service `id` the tenant sees to `[host]`. An unknown tenant
SHALL answer `404` with `{"error": "Tenant <id> is not present in database"}`.

#### Scenario: Tenant with routes

- **WHEN** a tenant has its own routes and a general route exists
- **THEN** `sites.default` maps each visible service `id` to its host

#### Scenario: Identity only

- **WHEN** the tenant `probe` has a domain name and a namespace
- **THEN** the answer has `tenantId` (its `externalId`) and `sites`, and no other field

#### Scenario: Unknown tenant

- **WHEN** the tenant is unknown
- **THEN** the status is `404`

### Requirement: Route schemes of all tenants

`GET /api/v1/routes` SHALL answer `200` with the route scheme of every tenant that has an `externalId`, in the shape of
`routes/{tenantId}`. The general routes SHALL be merged into each scheme unless `mergeGeneral` is `false`, and the same
parameter SHALL apply to `routes/{tenantId}`. The answer SHALL be `[]` when there are no tenants.

#### Scenario: Merged and unmerged

- **WHEN** a client calls `GET /api/v1/routes` and then `GET /api/v1/routes?mergeGeneral=false`
- **THEN** the first lists the general services in every scheme and the second lists only each tenant's own

#### Scenario: Tenant without an externalId

- **WHEN** a tenant has no `externalId`
- **THEN** it is not in the list

### Requirement: Search by host

`GET /api/v1/search?host=` SHALL answer `200` with the route scheme of every tenant that has the host among its own routes,
comparing hosts ignoring case and reading the parameter as a host that may carry a scheme and a path, and `[]` when
none does. A missing or empty `host` SHALL answer `400` with `{"error": "No host specified"}`, and a value that cannot be
parsed SHALL answer `400` with `{"error": "Host format is not valid"}`.

#### Scenario: Host with and without a scheme

- **WHEN** the host is `probe-ui.example.com` or `https://PROBE-UI.example.com/ui/`
- **THEN** the same one tenant is returned

#### Scenario: General route host

- **WHEN** the host belongs to a general route only
- **THEN** the answer is `[]`

#### Scenario: No host

- **WHEN** `host` is absent or empty
- **THEN** the status is `400` with `No host specified`

### Requirement: Site of a URL

`GET /api/v1/routes/{tenantId}/site` SHALL answer `200` with the text `default` when the tenant sees the host in the `url`
header, and `404` with `{"error": "Site not found"}` when it does not. A missing header SHALL answer `400` with
`{"error": "URL is not specified"}` and an unknown tenant `500`.

#### Scenario: Host on the tenant's site

- **WHEN** the `url` header is a host of the tenant's own or a general route
- **THEN** the body is `default`, as plain text

#### Scenario: Host not on the site

- **WHEN** the host is not among the tenant's routes, or is general and `mergeGeneral` is `false`
- **THEN** the status is `404`

### Requirement: Service name of the current tenant

`GET /api/v1/tenants/current/service/name` SHALL answer `200` with the service name of the tenant in the `Tenant` header
as a JSON string, `tenant-` and the lower-case tenant name cut to 63 characters. A missing header SHALL answer `400` with
`{"error": "Tenant id is not specified"}` and an unknown tenant `500`.

#### Scenario: Known tenant

- **WHEN** the tenant `probe` calls the endpoint
- **THEN** the body is `"tenant-probe"`

#### Scenario: Header missing

- **WHEN** the `Tenant` header is absent
- **THEN** the status is `400`

### Requirement: No authorization

Every endpoint SHALL answer any caller; the service SHALL NOT require a token or a role.

#### Scenario: Request without a token

- **WHEN** a client without a token calls `GET /api/v1/openshift-routes`
- **THEN** the answer is `200`

### Requirement: Endpoints that are not provided answer 404

With the flag true, a GET under `/api/v1` that is not one of the endpoints above SHALL answer `404` with
`{"error": "This site-management endpoint is not provided"}` and SHALL NOT be answered by the config-server routes.

#### Scenario: Three-segment path

- **WHEN** a client calls `GET /api/v1/validate`
- **THEN** the status is `404` with the error body, not `200` with a config-server environment

#### Scenario: Longer path

- **WHEN** a client calls `GET /api/v1/activate/create-os-tenant-alias-routes/perform/{tenantId}`
- **THEN** the status is `404` with the error body

### Requirement: Lists kept for status-only callers

`GET /api/v1/openshift-routes` SHALL answer `200` with every route as
`{metadata: {name, annotations}, spec: {host, path}}`, where the annotation
`netcracker.cloud/tenant.service.tenant.id` is the route's tenant or `GENERAL`, and with no `tls` block. `GET /api/v1/public-services`
SHALL answer `200` with `[]`.

#### Scenario: General and tenant route

- **WHEN** the file holds a general route and a tenant route
- **THEN** their tenant annotations are `GENERAL` and the tenant's `externalId`

#### Scenario: No routes

- **WHEN** the file holds no routes
- **THEN** the answer is `[]`

### Requirement: The APIs exist only under the declarative flag

The service SHALL register the site-management endpoints, under `/api/v1`, and the tenant-manager read endpoints, and
SHALL start the tenants file watcher, only when `DECLARATIVE_TENANT_ENABLED` is `true`, compared ignoring case. When it
is absent or has any other value the service SHALL register none of them and SHALL NOT read the tenants file.

#### Scenario: Flag absent

- **WHEN** `DECLARATIVE_TENANT_ENABLED` is not set
- **THEN** every site-management and tenant-manager endpoint answers `404`

#### Scenario: Flag false

- **WHEN** `DECLARATIVE_TENANT_ENABLED` is `false`
- **THEN** every site-management and tenant-manager endpoint answers `404`

#### Scenario: Flag true

- **WHEN** `DECLARATIVE_TENANT_ENABLED` is `True`
- **THEN** both APIs answer, and the site-management endpoints are served under `/api/v1`

### Requirement: Services for the replaced microservices

With `DECLARATIVE_TENANT_ENABLED` true the chart SHALL render the Services `site-management` and `tenant-manager`, each
exposing port 8080 and selecting the `core-legacy-api` pods. With it false the chart SHALL render neither, and its other
output SHALL be unchanged except for the flag's environment variable.

#### Scenario: Flag on

- **WHEN** the chart is rendered with the flag true
- **THEN** both Services are present beside `config-server`

#### Scenario: Flag off

- **WHEN** the chart is rendered with the flag false or unset
- **THEN** neither Service is present and only the `DECLARATIVE_TENANT_ENABLED` environment variable differs from the
  previous output

### Requirement: Site-management gateway route under the Istio mesh

With the flag true and `SERVICE_MESH_TYPE` `Istio`, the chart SHALL render an `HTTPRoute` for `/api/v1/site-management`
on the public, private and internal gateways that rewrites the prefix to `/api/v1/` and targets `site-management`. For
any other mesh type or with the flag off it SHALL render no `HTTPRoute`.

#### Scenario: Istio

- **WHEN** the flag is true and the mesh is `Istio`
- **THEN** the route is rendered, with the rewrite to `/api/v1/`

#### Scenario: Service name alias

- **WHEN** the flag is true and the mesh is `Istio`
- **THEN** the same route also sends `/api/v4/tenant-manager/manage/tenants/current/service/name` to `/api/v1/tenants/current/service/name` on `site-management`

#### Scenario: Core mesh

- **WHEN** the flag is true and the mesh is `Core`
- **THEN** no `HTTPRoute` is rendered

#### Scenario: Flag off

- **WHEN** the flag is false and the mesh is `Istio`
- **THEN** no `HTTPRoute` is rendered

### Requirement: Tenant-manager gateway routes under the Istio mesh

With the flag true, `SERVICE_MESH_TYPE` `Istio` and `BASELINE_ORIGIN` empty, the chart SHALL render `HTTPRoute`s for
`/api/v4/tenant-manager/manage` on the private and internal gateways and for `/api/v4/tenant-manager/registration` on
the public, private and internal gateways, both targeting `tenant-manager`.

#### Scenario: Istio baseline

- **WHEN** the flag is true, the mesh is `Istio` and `BASELINE_ORIGIN` is empty
- **THEN** both tenant-manager routes are rendered, and with the site-management route there are three

#### Scenario: Istio satellite

- **WHEN** the flag is true, the mesh is `Istio` and `BASELINE_ORIGIN` is set
- **THEN** only the site-management route is rendered
