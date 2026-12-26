# Proposal

## Why

With deploy-time tenants, tenants and routes are declared by operators, and the only callers of site-management's GET
API are Cloud Core and Cloud-Admin. They already read tenant-manager, and tenant-manager's tenant response already has
`services` and `routes` fields. The mini-core replacement can therefore read the route configuration directly and put
it in the existing tenant-manager responses. No tenant-manager endpoint or response path needs to change.

## What Changes

- Remove the site-management read API, its Service, its gateway routes and its `site` package. Requests to
  `/api/v1/...` and `/api/v1/site-management/...` answer `404`.
- Keep the existing tenant-manager endpoints exactly as they are:
  - `GET /api/v4/tenant-manager/manage/tenants`
  - `GET /api/v4/tenant-manager/manage/tenants/{objectId}`
  - `GET /api/v4/tenant-manager/registration/tenants?dns={dns}`
  - `GET /api/v4/tenant-manager/registration/tenants/{id}/name`
  - `/api/v4/tenant-manager/watch`
- Fill the existing `services` and `routes` fields in the tenant list and single-tenant responses from the mounted
  tenants file. The list fills `routes` when `routes=true`; the detail read always fills it. No new endpoint is
  introduced.
- Read common routes from the top-level `routes` array of `tenants.json`, tenant routes from each tenant's own `routes`
  array, and common external hosts from `common-external-routes.json` in the existing mounted ConfigMaps. The file-backed
  route repository can later be replaced by a tenant-manager store without changing the API.
- Keep every endpoint open and read-only, as the tenant-manager read API is.
- Remove the `site-management` chart resources. The tenant-manager Service and gateway routes remain unchanged.

Not included: every site-management write, `annotated-routes-bulk`, new tenant-manager paths, a separate identity-provider
endpoint, several sites per tenant, cluster discovery, forwarding to a baseline, and authorization. The tenant-manager
operator that will own writes is a later change.

## Capabilities

### New Capabilities

- none.

### Modified Capabilities

- `tenant-manager-read-api`: the existing tenant responses gain their route data from mounted configuration; no REST
  path changes.

## Impact

- `core-legacy-api/core-legacy-api-service`: remove `site`; add internal `tenant/routes` (model, service, file
  repository and settings); extend the existing tenant controllers/models/tests; add the routes to `tenants.json` and
  keep only `declarative.tenant.file` plus `tenant.common.file` in `application.yaml`; regenerate Swagger.
- `core-legacy-api/docs`: fold the route data into `07-tenant-manager-read-api.md`, remove
  `08-site-management-read-api.md`, update the README.
- `core-legacy-api/helm-templates/core-legacy-api`: remove the three site-management resources; leave the
  tenant-manager Service and routes as they were.
- Consumers: no tenant-manager path changes. Cloud Core and Cloud-Admin read the route data from the existing tenant
  responses; no site-management path remains.
