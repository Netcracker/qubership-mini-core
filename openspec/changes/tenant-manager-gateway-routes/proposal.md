# Proposal: Gateway routes for the tenant-manager API

Jira: CPCAP-17119

## Why

`core-legacy-api` serves `/api/v4/tenant-manager/...` on its `config-server` Service but declares no gateway route: the
service was never exposed through a gateway. Consumers such as cdc-reportingdb-provider, site-management, maas-agent and
the BSS services reach tenant-manager through `internal-gateway-service`, and the old tenant-manager routes disappear
with its release. Without routes the replacement answers only inside its namespace.

## What Changes

The chart SHALL render one route set for the configured mesh type, selected by `SERVICE_MESH_TYPE`:

| `SERVICE_MESH_TYPE` | Resource | Attachment |
|---------------------|----------|------------|
| `Core` (default) | `core.netcracker.com/v1`, `kind: Mesh`, `subKind: RouteConfiguration` | `gateways: ["internal-gateway-service"]` |
| `Istio` | `gateway.networking.k8s.io/v1`, `kind: HTTPRoute` | `parentRefs` to the `internal-gateway-service` Service |

Both route sets forward the `PathPrefix /api/v4/tenant-manager` to `config-server:8080`. The prefix covers the three REST
endpoints and `/api/v4/tenant-manager/watch`, so no per-endpoint rule is needed.

The chart SHALL also create a `tenant-manager` Service on port 8080 selecting the `core-legacy-api` pods, so a consumer
that resolves `http://tenant-manager:8080` (maas-agent's default) keeps working after the tenant-manager release is
removed. Both route sets SHALL send traffic to that Service.

`SERVICE_MESH_TYPE` SHALL be a chart value with the enum `Core` / `Istio`, default `Core`, validated by
`values.schema.json`.

## In scope

- `SERVICE_MESH_TYPE` in `values.yaml` and `values.schema.json`.
- A `tenant-manager` Service on port 8080 selecting the `core-legacy-api` pods.
- A Core Mesh `RouteConfiguration` template guarded by `SERVICE_MESH_TYPE == "Core"`.
- An Istio `HTTPRoute` template guarded by `SERVICE_MESH_TYPE == "Istio"`.
- A short "Gateway routes" section in `core-legacy-api/docs/07-tenant-manager-read-api.md`.
- `helm template` verification that each mode renders only its own route set.

## Non-goals

- Public and private gateway routes. BSS reaches the API through `internal-gateway-service`; add the other gateways only
  when a consumer needs them.
- Runtime route registration through `qubership-core-lib-go-rest-utils/route-registration`. It covers Core only and
  would make the service depend on Control Plane at startup.
- Routes for other services, and the removal of the tenant-manager/site-management releases.

## Compatibility

- The served paths and payloads do not change; only their reachability through a gateway.
- `SERVICE_MESH_TYPE` defaults to `Core`, matching the existing deployment model; Istio environments must set it
  explicitly, as they already do for every other chart.
- The Core route uses the same `internal-gateway-service` virtual host and prefix that the tenant-manager release used,
  so consumers keep their configured `INTERNAL_GATEWAY_SERVICE` URL.
- The `tenant-manager` Service takes the name the old release used. The old release must be removed first, or the chart
  install fails on the existing Service.

## Approach

- `helm-templates/core-legacy-api/templates/routeconfiguration-mesh.yaml` (Core).
- `helm-templates/core-legacy-api/templates/httproute.yaml` (Istio).
- `values.yaml` / `values.schema.json` for `SERVICE_MESH_TYPE`.
- Delta spec: `specs/tenant-manager-gateway-routes/spec.md`.

## Links

- Served API and deployment: [docs/07-tenant-manager-read-api.md](../../../core-legacy-api/docs/07-tenant-manager-read-api.md)
- Platform route examples: `access-control/.../routeconfiguration-mesh.yaml` (Core internal gateway),
  `qubership-core-mesh-config/templates/routes.yaml` (Istio internal fallback).
