# Tasks

## 1. Mesh type value

Requirement: Mesh type selection

- [x] 1.1 Add `SERVICE_MESH_TYPE: 'Core'` to `values.yaml`
- [x] 1.2 Add the `SERVICE_MESH_TYPE` property with the enum `Core` / `Istio`, default `Core`, to `values.schema.json`
- [x] 1.3 Export `SERVICE_MESH_TYPE` to the Deployment environment, because the route registrar reads it from there;
      verify with `helm template` that the variable is present in both modes

## 2. Tenant-manager Service

Requirement: Tenant-manager Service

- [x] 2.1 Add `Service/tenant-manager` on port 8080 with the same selector as `Service/config-server`, on a baseline
- [x] 2.2 Verify with `helm template` that the Service renders with port and target port 8080 and the `core-legacy-api`
      pod selector

## 3. Core routes

Requirement: Core route registration

- [x] 3.1 Add `tenant/routes.go` with the three routes and their `RouteType`s, and register them from `lib/runner.go`
      with `route-registration`; verify with a unit test on the route set
- [x] 3.2 Skip registration in a satellite, where the name resolves to the baseline (`BASELINE_ORIGIN` set); verify with
      a unit test on the satellite check
- [x] 3.3 Remove the `Mesh`/`RouteConfiguration` templates and verify that no `Mesh` resource is rendered in any mode

## 4. Istio routes

Requirement: Istio gateway routes

- [x] 4.1 Internal `HTTPRoute`: parent `Service/internal-gateway-service`, `PathPrefix /api/v4/tenant-manager`
- [x] 4.2 Private `HTTPRoute`: parents `Gateway/private-gateway` and `Service/internal-gateway-service`,
      `PathPrefix /api/v4/tenant-manager/manage`
- [x] 4.3 Public `HTTPRoute`: parents `Gateway/public-gateway`, `Gateway/private-gateway` and
      `Service/internal-gateway-service`, `PathPrefix /api/v4/tenant-manager/registration`
- [x] 4.4 Verify with `helm template` that the three render under `SERVICE_MESH_TYPE=Istio` and none under `Core`, with
      `tenant-manager:8080` as every backend

## 5. Documentation

- [x] 5.1 Rewrite the "Gateway routes" section of `core-legacy-api/docs/07-tenant-manager-read-api.md`: the three route
      types, registration in Core, `HTTPRoute` in Istio, and the `tenant-manager` Service backend

## 6. Verification

- [x] 6.1 `helm template` in both modes: no `Mesh`, three `HTTPRoute` only in Istio, the `tenant-manager` Service always
      present on a baseline, `SERVICE_MESH_TYPE` in the Deployment environment
- [x] 6.2 `helm lint` passes
- [x] 6.3 `go build ./...` and `go test ./tenant/...` pass with the registrar wired in

## Out of scope

- The registration write endpoint (`POST /registration/tenants`).
- Composite satellites, specified by `../tenant-manager-composite-topology`.
- End-to-end checks through a live gateway, which belong to the watch change and the deployment.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-gateway-routes` once the review is satisfied.
