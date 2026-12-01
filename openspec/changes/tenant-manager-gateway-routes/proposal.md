# Proposal: Gateway routes for the tenant-manager API

Jira: CPCAP-17119

## Why

`core-legacy-api` serves `/api/v4/tenant-manager/...` on its `config-server` Service but declares no gateway route: the
service was never exposed through a gateway. Consumers such as cdc-reportingdb-provider, site-management, IDP, maas-agent
and the BSS services reach tenant-manager through `internal-gateway-service`; domain-resolver-frontend resolves `?dns=`
through the public gateway. The old tenant-manager routes disappear with its release, and without replacements the
service answers only inside its namespace.

## What Changes

The chart SHALL render the same gateway coverage tenant-manager used, selected by `SERVICE_MESH_TYPE`:

| Paths | Gateways | Core | Istio |
|-------|----------|------|-------|
| `/api/v4/tenant-manager` (also `/watch`) | internal | `Mesh`/`RouteConfiguration` on `internal-gateway-service` | `HTTPRoute` with the `internal-gateway-service` Service parent |
| `/api/v4/tenant-manager/manage`, `/api/v4/tenant-manager/registration` | private | `Mesh`/`RouteConfiguration` on `private-gateway-service` | `HTTPRoute` with the `private-gateway` Gateway parent |
| `/api/v4/tenant-manager/registration` | public | `Mesh`/`RouteConfiguration` on `public-gateway-service` | `HTTPRoute` with the `public-gateway` Gateway parent |

This mirrors tenant-manager's `RouteType.INTERNAL`, `PRIVATE` and `PUBLIC` registrations: internal covers every path,
private adds `manage` and `registration`, public adds `registration`. The public registration route is required because
domain-resolver-frontend resolves `?dns=` through the public gateway.

The chart SHALL also create a `tenant-manager` Service on port 8080 selecting the `core-legacy-api` pods, so a consumer
that resolves `http://tenant-manager:8080` (maas-agent's default) keeps working after the tenant-manager release is
removed. Every route SHALL send traffic to that Service.

`SERVICE_MESH_TYPE` SHALL be a chart value with the enum `Core` / `Istio`, default `Core`, validated by
`values.schema.json`.

## In scope

- `SERVICE_MESH_TYPE` in `values.yaml` and `values.schema.json`.
- A `tenant-manager` Service on port 8080 selecting the `core-legacy-api` pods.
- Core Mesh `RouteConfiguration` templates for the internal, private and public gateways, guarded by
  `SERVICE_MESH_TYPE == "Core"`.
- Istio `HTTPRoute` templates for the same three gateways, guarded by `SERVICE_MESH_TYPE == "Istio"`.
- A short "Gateway routes" section in `core-legacy-api/docs/07-tenant-manager-read-api.md`.
- `helm template` verification that each mode renders only its own route set.

## Non-goals

- The registration write endpoint (`POST /registration/tenants`); the mock serves only the GET lookup.
- Runtime route registration through `qubership-core-lib-go-rest-utils/route-registration`. It covers Core only and
  would make the service depend on Control Plane at startup.
- Routes for other services, and the removal of the tenant-manager/site-management releases.

## Compatibility

- The served paths and payloads do not change; only their reachability through a gateway.
- `SERVICE_MESH_TYPE` defaults to `Core`, matching the existing deployment model; Istio environments must set it
  explicitly, as they already do for every other chart.
- The routes use the same gateway names and prefixes as the tenant-manager release, so consumers keep their configured
  gateway URLs: `INTERNAL_GATEWAY_SERVICE` for BSS, Cloud Core and IDP, the public gateway for domain-resolver-frontend.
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
