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

## 3. Core routes

Requirement: Core gateway routes

- [x] 3.1 Internal `Mesh`/`RouteConfiguration` on `internal-gateway-service`: prefix `/api/v4/tenant-manager` to
      `tenant-manager:8080`
- [x] 3.2 Private `Mesh`/`RouteConfiguration` on `private-gateway-service`: prefixes `/api/v4/tenant-manager/manage` and
      `/api/v4/tenant-manager/registration`
- [x] 3.3 Public `Mesh`/`RouteConfiguration` on `public-gateway-service`: prefix
      `/api/v4/tenant-manager/registration`
- [x] 3.4 Verify with `helm template` that all three render under `SERVICE_MESH_TYPE=Core` and none under `Istio`

## 4. Istio routes

Requirement: Istio gateway routes

- [x] 4.1 Internal `HTTPRoute` with the `internal-gateway-service` Service parent and the `/api/v4/tenant-manager` prefix
- [x] 4.2 Private `HTTPRoute` with the `private-gateway` Gateway parent and the `/manage` and `/registration` prefixes
- [x] 4.3 Public `HTTPRoute` with the `public-gateway` Gateway parent and the `/registration` prefix
- [x] 4.4 Verify with `helm template` that all three render under `SERVICE_MESH_TYPE=Istio` and none under `Core`

## 5. Documentation

- [x] 5.1 Add a "Gateway routes" section to `core-legacy-api/docs/07-tenant-manager-read-api.md` with the three gateway
      groups, the two mesh types and the `tenant-manager` Service backend

## 6. Verification

- [x] 6.1 `helm template` in both modes: only the matching route set appears, the `tenant-manager` Service is present,
      and every route points at `tenant-manager:8080`
- [x] 6.2 `helm lint` passes

## Out of scope

- The registration write endpoint (`POST /registration/tenants`).
- Runtime registration through the Go library.
- End-to-end checks through a live gateway, which belong to the watch change and the deployment.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-gateway-routes` once the review is satisfied.
