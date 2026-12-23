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

- **Core** (`SERVICE_MESH_TYPE=Core`): the chart declares three `core.netcracker.com/v1` `Mesh` resources with
  `subKind: RouteConfiguration`, one per gateway, which core-operator reconciles into control-plane - the declarative
  form access-control and the BSS charts use, and the same object the platform's route registrar posts. Nothing is
  registered from the process.
- **Istio** (`SERVICE_MESH_TYPE=Istio`): the chart renders three `HTTPRoute` resources shaped like tenant-manager's own
  templates: `internal-gateway-service` as a Service parent, `private-gateway` and `public-gateway` as Gateway parents
  that also carry the narrower route types.

The public registration route is required because domain-resolver-frontend resolves `?dns=` through the public gateway.
The chart SHALL also create the `tenant-manager` Service on port 8080 that direct consumers such as maas-agent resolve,
and both route sets SHALL send traffic to it.

`SERVICE_MESH_TYPE` SHALL be a chart value with the enum `Core` / `Istio`, default `Core`, validated by
`values.schema.json`, and SHALL be passed to the process, as tenant-manager's chart does.

Both route sets SHALL point at the literal `tenant-manager` Service on port 8080 - the alias direct consumers resolve and
the name the old release used, which the pipeline's own `DEPLOYMENT_RESOURCE_NAME` (`core-legacy-api-v1`) cannot supply.
`DEPLOYMENT_VERSION`, set by the pipeline, SHALL fill the Core routes' `version` field.

## In scope

- `SERVICE_MESH_TYPE` in `values.yaml`, `values.schema.json` and the Deployment environment.
- A `tenant-manager` Service on port 8080 selecting the `core-legacy-api` pods, on a baseline deployment.
- `templates/routeconfiguration-mesh.yaml` with the three Core `Mesh` resources.
- Removal of the runtime route registration (`tenant/routes.go`, its test and its call in `lib/runner.go`).
- An Istio `HTTPRoute` template for the three route types.
- `DEPLOYMENT_VERSION` in `values.yaml` and `values.schema.json`.
- A "Gateway routes" section in `core-legacy-api/docs/07-tenant-manager-read-api.md`.
- `helm template` verification of both mesh types.

## Non-goals

- The registration write endpoint (`POST /registration/tenants`); the mock serves only the GET lookup.
- Registering routes from the process with `qubership-core-lib-go-rest-utils/v2/route-registration`. It would state the
  same three prefixes a second time, in a second notation, and register the `core-legacy-api` microservice URL instead of
  the `tenant-manager` Service the gateways and direct consumers use.
- Routes for other services, and the removal of the tenant-manager/site-management releases.
- Composite satellites: specified by `../tenant-manager-composite-topology`.

## Compatibility

- The served paths and payloads do not change; only their reachability through a gateway.
- `SERVICE_MESH_TYPE` defaults to `Core`, matching the existing deployment model; Istio environments must set it
  explicitly, as they already do for every other chart.
- The route types and gateway names are tenant-manager's own, so consumers keep their configured gateway URLs:
  `internal-gateway-service` for BSS, Cloud Core and IDP, the public gateway for domain-resolver-frontend.
- Routes now appear when the deployer applies the CRs and core-operator reconciles, within the same rollout, instead of
  when the pod starts.
- The `tenant-manager` Service takes the name the old release used.

## Approach

- `helm-templates/core-legacy-api/templates/routeconfiguration-mesh.yaml` (Core), `templates/httproute.yaml` (Istio).
- `values.yaml` / `values.schema.json` for `SERVICE_MESH_TYPE` and `DEPLOYMENT_VERSION`.
- `core-legacy-api-service/tenant/routes.go` and its call in `lib/runner.go` are removed.
- Delta spec: `specs/tenant-manager-gateway-routes/spec.md`.

## Links

- Served API and deployment: [docs/07-tenant-manager-read-api.md](../../../../core-legacy-api/docs/07-tenant-manager-read-api.md)
- Platform contract: control-plane's `RouteConfiguration` (`docs/mesh/development-guide.md` in
  `qubership-core-control-plane`), core-operator's `kind: Mesh` wrapper.
- Reference templates: `tenant-manager/helm-templates/tenant-manager/templates/annotations-httproutes.yaml` and
  `source-code-httproutes.yaml` (Istio), `lead-management-core-service` and `permissions-manager-be`
  `templates/routeconfiguration-mesh.yaml` (Core).
