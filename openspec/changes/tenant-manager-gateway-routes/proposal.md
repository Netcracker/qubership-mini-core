# Proposal: Gateway routes for the tenant-manager API

Jira: CPCAP-17119

## Why

`core-legacy-api` serves `/api/v4/tenant-manager/...` on its `config-server` Service but declares no gateway route: the
service was never exposed through a gateway. Consumers such as cdc-reportingdb-provider, site-management, IDP, maas-agent
and the BSS services reach tenant-manager through `internal-gateway-service`; domain-resolver-frontend resolves `?dns=`
through the public gateway. The old tenant-manager routes disappear with its release, and without replacements the
service answers only inside its namespace.

## What Changes

The read API SHALL be reachable through the same gateways tenant-manager served, using the mechanism each mesh type uses
in this platform:

| Paths | Route type | Gateways |
|-------|------------|----------|
| `/api/v4/tenant-manager` (also `/watch`) | `INTERNAL` | internal |
| `/api/v4/tenant-manager/manage` | `PRIVATE` | private + internal |
| `/api/v4/tenant-manager/registration` | `PUBLIC` | public + private + internal |

- **Core** (`SERVICE_MESH_TYPE=Core`): the process registers these routes with control-plane at startup through
  `qubership-core-lib-go-rest-utils/v2/route-registration`, exactly as tenant-manager's `@Route` annotations and every
  other Cloud Core service do. The chart renders no route resource.
- **Istio** (`SERVICE_MESH_TYPE=Istio`): the registrar is a no-op by design, and the chart renders three `HTTPRoute`
  resources shaped like tenant-manager's own templates: `internal-gateway-service` as a Service parent, `private-gateway`
  and `public-gateway` as Gateway parents that also carry the narrower route types.

The public registration route is required because domain-resolver-frontend resolves `?dns=` through the public gateway.
The chart SHALL also create the `tenant-manager` Service on port 8080 that direct consumers such as maas-agent resolve,
and both route mechanisms SHALL send traffic to it.

`SERVICE_MESH_TYPE` SHALL be a chart value with the enum `Core` / `Istio`, default `Core`, validated by
`values.schema.json`, and SHALL be passed to the process because the registrar reads it from the environment.

## In scope

- `SERVICE_MESH_TYPE` in `values.yaml`, `values.schema.json` and the Deployment environment.
- A `tenant-manager` Service on port 8080 selecting the `core-legacy-api` pods, on a baseline deployment.
- `tenant/routes.go` with the three routes and their registration, called from `lib/runner.go`.
- An Istio `HTTPRoute` template for the three route types.
- A "Gateway routes" section in `core-legacy-api/docs/07-tenant-manager-read-api.md`.
- `helm template` verification of both mesh types.

## Non-goals

- The registration write endpoint (`POST /registration/tenants`); the mock serves only the GET lookup.
- Declarative `core.netcracker.com` `Mesh`/`RouteConfiguration` resources for the Core mesh. Control Plane owns the route
  state of a Core deployment, the platform's services register their own API with it, and a hand-written CR duplicates
  that state with fields that are not the service's to know.
- Routes for other services, and the removal of the tenant-manager/site-management releases.
- Composite satellites: specified by `../tenant-manager-composite-topology`.

## Compatibility

- The served paths and payloads do not change; only their reachability through a gateway.
- `SERVICE_MESH_TYPE` defaults to `Core`, matching the existing deployment model; Istio environments must set it
  explicitly, as they already do for every other chart.
- The route types and gateway names are tenant-manager's own, so consumers keep their configured gateway URLs:
  `internal-gateway-service` for BSS, Cloud Core and IDP, the public gateway for domain-resolver-frontend.
- In Core mode the service now calls control-plane at startup, as every other Cloud Core service does; without it the
  registration retries until control-plane answers. In Istio mode the process makes no such call.
- The `tenant-manager` Service takes the name the old release used.

## Approach

- `core-legacy-api-service/tenant/routes.go`, `lib/runner.go` (Core).
- `helm-templates/core-legacy-api/templates/httproute.yaml` (Istio).
- `values.yaml` / `values.schema.json` / `templates/deployment.yaml` for `SERVICE_MESH_TYPE`.
- Delta spec: `specs/tenant-manager-gateway-routes/spec.md`.

## Links

- Served API and deployment: [docs/07-tenant-manager-read-api.md](../../../core-legacy-api/docs/07-tenant-manager-read-api.md)
- Platform mechanism: `qubership-core-lib-go-rest-utils/route-registration` (`RouteType`, `WithRoutes`, `Register`).
- Reference templates: `tenant-manager/helm-templates/tenant-manager/templates/annotations-httproutes.yaml` and
  `source-code-httproutes.yaml` (Istio), `site-management/.../deployment.yaml` and `.../routes.yaml` (both modes).
