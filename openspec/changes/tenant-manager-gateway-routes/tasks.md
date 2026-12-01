# Tasks

## 1. Mesh type value

Requirement: Mesh type selection

- [x] 1.1 Add `SERVICE_MESH_TYPE: 'Core'` to `values.yaml`
- [x] 1.2 Add the `SERVICE_MESH_TYPE` property with the enum `Core` / `Istio`, default `Core`, to `values.schema.json`

## 2. Tenant-manager Service

Requirement: Tenant-manager Service

- [x] 2.1 Add `templates/service.yaml` entry `Service/tenant-manager` on port 8080 with the same selector as
      `Service/config-server`
- [x] 2.2 Verify with `helm template` that the Service renders with port and target port 8080 and the `core-legacy-api`
      pod selector

## 3. Core route

Requirement: Core gateway route

- [x] 3.1 Add `templates/routeconfiguration-mesh.yaml` guarded by `SERVICE_MESH_TYPE == "Core"`: `Mesh`,
      `subKind: RouteConfiguration`, `gateways: ["internal-gateway-service"]`, `PathPrefix /api/v4/tenant-manager` to
      `tenant-manager:8080`
- [x] 3.2 Verify with `helm template` that the Core resource renders with the guard on and does not render for `Istio`

## 4. Istio route

Requirement: Istio gateway route

- [x] 4.1 Add `templates/httproute.yaml` guarded by `SERVICE_MESH_TYPE == "Istio"`: `HTTPRoute` with a Service parentRef
      `internal-gateway-service`, the same prefix and the `tenant-manager` backend
- [x] 4.2 Verify with `helm template` that the `HTTPRoute` renders with the guard on and does not render for `Core`

## 5. Documentation

- [x] 5.1 Add a "Gateway routes" section to `core-legacy-api/docs/07-tenant-manager-read-api.md`, stating the prefix,
      the two mesh types and the `tenant-manager` Service backend

## 6. Verification

- [x] 6.1 `helm template` in both modes: only the matching route set appears, the `tenant-manager` Service is present,
      and both routes point at `tenant-manager:8080` with `/api/v4/tenant-manager`
- [x] 6.2 `helm lint` passes

## Out of scope

- Public and private gateway routes.
- Runtime registration through the Go library.
- End-to-end checks through a live gateway, which belong to the watch change and the deployment.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-gateway-routes` once the review is satisfied.
