# Proposal

## Why

With deploy-time tenants, tenants and routes are declared by operators and the site-management microservice has no
state of its own to keep. Its remaining callers only read: control-plane checks the trusted hosts and the current
tenant's services, the validation image checks the route and service lists, the smoke collections read a tenant's route
scheme, and composite satellites ask for the identity-provider route. `qubership-mini-core` already replaces
tenant-manager's reads from a mounted ConfigMap. This change does the same for site-management, so the microservice
can be left out.

## What Changes

- Serve twelve read endpoints under `/api/v1`, the paths site-management itself served: `trusted-hosts`, `trusted-hosts/{tenantId}`,
  `annotated-routes`, `identity-provider-route`, `tenants/current/services`, `tenants/current/service/name`, `routes`,
  `routes/{tenantId}`, `routes/{tenantId}/site`, `search`, `openshift-routes` and `public-services`, and the
  `/api/v4/tenant-manager/manage/tenants/current/service/name` alias.
- No authorization: every endpoint answers any caller (`permitAll`), as the tenant-manager read API does.
- Take tenants from the existing tenant snapshot, by `externalId`, and routes from an optional `routes.json` in the same
  ConfigMap. The file is read on every request.
- Add the flag `DECLARATIVE_TENANT_ENABLED` (default `false`). Only when it is `true` does the service register the
  site-management and tenant-manager read APIs; with it off nothing is registered and the tenants file is not read.
- With the flag on, the chart renders the Services `site-management` and `tenant-manager`, both selecting the
  `core-legacy-api` pods, and, for the Istio mesh, the `HTTPRoute` resources of the two APIs. With the flag off the chart
  output is unchanged apart from the flag's environment variable.
- Keep what callers depend on: paths, status codes, the `{"error": ...}` body, the scheme taken from the `async`
  query parameter, `500` for an unknown tenant on `trusted-hosts/{tenantId}`, and the field names and URL shape of
  every answer.

Not included, and deliberately so: every write (registration, route changes, activation, validation, the
redirect-URI sync to identity-provider, mail); `annotated-routes-bulk`, whose only caller was the tenant-manager
microservice; authorization; several sites per tenant; cluster discovery; forwarding to a baseline in a composite
satellite.

## Capabilities

### New Capabilities

- `site-management-read-api`: the routes file, which routes a tenant sees, and the twelve GET endpoints.

### Modified Capabilities

- none.

## Impact

- `core-legacy-api/core-legacy-api-service`: new `site` package, the flag and the registration in `lib/runner.go`, the
  `declarative.tenant.enabled` and `site.routes.file` defaults in `application.yaml`, regenerated swagger docs.
- `core-legacy-api/docs` and the README: one page and one row.
- `core-legacy-api/helm-templates/core-legacy-api`: `alias-services.yaml`, `httproutes.yaml`, two predicates in
  `_helpers.tpl`, the flag in `deployment.yaml`, and `values.yaml` and `values.schema.json` entries for the flag, the mesh
  type and the gateway names. The tenants ConfigMap and its mount exist; `routes.json` is another key in it.
- Consumers: unchanged for the endpoints above. The differences are listed in `docs/07-site-management-read-api.md`.
