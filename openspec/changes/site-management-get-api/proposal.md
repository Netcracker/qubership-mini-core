# Proposal

## Why

With deploy-time tenants, tenants and routes are declared by operators and the site-management microservice has no
state of its own to keep. Its remaining callers only read: control-plane checks the trusted hosts and the current
tenant's services, the validation image checks the route and service lists, the smoke collections read a tenant's route
scheme, and composite satellites ask for the identity-provider route. `qubership-mini-core` already replaces
tenant-manager's reads from a mounted ConfigMap. This change does the same for site-management, so the microservice
can be left out.

## What Changes

- Serve nine read endpoints under `/api/v1`, the paths site-management itself served: `trusted-hosts`,
  `trusted-hosts/{tenantId}`, `annotated-routes`, `identity-provider-route`, `tenants/current/services`,
  `tenants/current/service/name`, `routes/{tenantId}`, `openshift-routes` and `public-services`, and the
  `/api/v4/tenant-manager/manage/tenants/current/service/name` alias. `routes` (all schemes), `routes/{tenantId}/site` and
  `search` are not served: no caller was found outside site-management's own tests and documentation.
- No authorization: every endpoint answers any caller (`permitAll`), as the tenant-manager read API does.
- Take tenants from the existing tenant snapshot, by `externalId`, and routes from an optional `routes.json` in the same
  ConfigMap. The file is read on every request through a `RouteRepository`, so the source can become the tenant-manager
  store once that store holds routes. The site package is split into controller, service and repository: the controller
  only translates HTTP, the service holds the rules and the repository owns the source.
- Add the flag `DECLARATIVE_TENANT_ENABLED` (default `false`). Only when it is `true` does the service register the
  site-management and tenant-manager read APIs; with it off nothing is registered and the tenants file is not read.
- With the flag on and a baseline, the chart renders the `site-management` Service (a satellite gets an `ExternalName` stub
  to the baseline instead) and the site-management gateway routes: `Mesh` resources for the Core mesh, one `HTTPRoute` for
  Istio. The `tenant-manager` Service and routes belong to the tenant-manager change.
- Keep what callers depend on: paths, status codes, the `{"error": ...}` body, the scheme taken from the `async`
  query parameter, `500` for an unknown tenant on `trusted-hosts/{tenantId}`, and the field names and URL shape of
  every answer. The services lists keep the service `id` because the Control Panel reads it.

Not included, and deliberately so: every write (registration, route changes, activation, validation, the
redirect-URI sync to identity-provider, mail); `annotated-routes-bulk`, whose only caller was the tenant-manager
microservice; authorization; several sites per tenant; cluster discovery; forwarding to a baseline in a composite
satellite.

## Capabilities

### New Capabilities

- `site-management-read-api`: the routes file, which routes a tenant sees, and the nine GET endpoints.

### Modified Capabilities

- none.

## Impact

- `core-legacy-api/core-legacy-api-service`: new `site` model package with `controller`, `service` and `repository`
  subpackages, the flag and the registration in `lib/runner.go`, the `declarative.tenant.enabled` and `site.routes.file`
  defaults in `application.yaml`, regenerated swagger docs.
- `core-legacy-api/docs` and the README: one page and one row.
- `core-legacy-api/helm-templates/core-legacy-api`: `site-management-service.yaml`, `site-management-httproute.yaml` and
  `site-management-routeconfiguration-mesh.yaml`. The flag and the mesh type are defined by the tenant-manager change in
  `values.yaml`. The tenants ConfigMap and its mount exist; `routes.json` is another key in it.
- Consumers: unchanged for the endpoints above. The differences are listed in `docs/08-site-management-read-api.md`.
