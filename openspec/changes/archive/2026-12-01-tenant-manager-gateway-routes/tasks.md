# Tasks

## 1. Mesh type value

Requirement: Mesh type selection

- [x] 1.1 Add `SERVICE_MESH_TYPE: 'Core'` to `values.yaml`
- [x] 1.2 Add the `SERVICE_MESH_TYPE` property with the enum `Core` / `Istio`, default `Core`, to `values.schema.json`
- [x] 1.3 Export `SERVICE_MESH_TYPE` to the Deployment environment, as tenant-manager's chart does; verify with
      `helm template` that the variable is present in both modes

## 2. Tenant-manager Service

Requirement: Tenant-manager Service

- [x] 2.1 Add `Service/tenant-manager` on port 8080 with the same selector as `Service/config-server`, on a baseline
- [x] 2.2 Verify with `helm template` that the Service renders with port and target port 8080 and the `core-legacy-api`
      pod selector

## 3. Core routes

Requirement: Core mesh routes

- [x] 3.1 Add `templates/routeconfiguration-mesh.yaml` with three `Mesh`/`RouteConfiguration` resources, one per
      gateway, gated on `SERVICE_MESH_TYPE=Core` and an empty `BASELINE_ORIGIN`; every rule sets `allowed: true`
- [x] 3.2 Delete `tenant/routes.go`, `tenant/routes_test.go` and the `tenant.RegisterGatewayRoutes()` call from
      `lib/runner.go`, so nothing registers routes at runtime and the two forms cannot both write the same prefixes
- [x] 3.3 Verify with `helm template` that `Core` renders three `Mesh` resources and no `HTTPRoute`, `Istio` the
      reverse, and a satellite neither
- [x] 3.4 Guard this template, the `HTTPRoute` template, the `tenant-manager` Service and the satellite stub with
      `DECLARATIVE_TENANT_ENABLED`, which is specified by `../tenant-manager-declarative-mode`

## 4. Resource name and version

Requirements: The tenant-manager Service name is fixed, Deployment version on the Core routes

- [x] 4.1 Add `DEPLOYMENT_VERSION: ''` to `values.yaml` and `values.schema.json`; the deployment pipeline sets it
- [x] 4.2 Keep the literal `tenant-manager` for the Service, the Core `endpoint` and the Istio `backendRefs`, and check
      that a rendered `DEPLOYMENT_RESOURCE_NAME=core-legacy-api-v1` does not rename any of them
- [x] 4.3 Put `DEPLOYMENT_VERSION` into `routeConfiguration.version`
- [x] 4.4 Verify with `helm template` that the version reaches all three resources and that the endpoints stay
      `http://tenant-manager:8080`

## 5. Istio routes

Requirement: Istio gateway routes

- [x] 5.1 Internal `HTTPRoute`: parent `Service/internal-gateway-service`, `PathPrefix /api/v4/tenant-manager`
- [x] 5.2 Private `HTTPRoute`: parents `Gateway/private-gateway` and `Service/internal-gateway-service`,
      `PathPrefix /api/v4/tenant-manager/manage`
- [x] 5.3 Public `HTTPRoute`: parents `Gateway/public-gateway`, `Gateway/private-gateway` and
      `Service/internal-gateway-service`, `PathPrefix /api/v4/tenant-manager/registration`
- [x] 5.4 Verify with `helm template` that the three render under `SERVICE_MESH_TYPE=Istio` and none under `Core`, with
      the `tenant-manager` Service on port 8080 as every backend

## 6. Documentation

- [x] 6.1 Rewrite the "Gateway routes" section of `core-legacy-api/docs/07-tenant-manager-read-api.md`: the three route
      types, declarative `Mesh` resources in Core, `HTTPRoute` in Istio, and the one resource name both use

## 7. Verification

- [x] 7.1 `helm template` in both modes: three `Mesh` only in Core, three `HTTPRoute` only in Istio, the
      `tenant-manager` Service always present on a baseline, `SERVICE_MESH_TYPE` in the Deployment environment
- [x] 7.2 `helm template` on a satellite: no route resource in either mode, only the `ExternalName` Service
- [x] 7.3 `helm lint` passes
- [x] 7.4 `gofmt`, `go build ./...`, `go vet ./...` and `go test ./...` pass with the registrar removed

## Out of scope

- The registration write endpoint (`POST /registration/tenants`).
- Composite satellites, specified by `../tenant-manager-composite-topology`.
- End-to-end checks through a live gateway, which belong to the watch change and the deployment.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-gateway-routes` once the review is satisfied.
