# Tasks

## 1. Baseline and satellite Service

Requirements: Baseline renders the tenant-manager Service and routes; Satellite resolves tenant-manager to the baseline

- [x] 1.1 Guard the `tenant-manager` Service in `templates/service.yaml` with `empty .Values.BASELINE_ORIGIN`, leaving
      `config-server` unconditional
- [x] 1.2 Add `templates/servicestub.yaml` with tenant-manager's template: `ExternalName`, port 8080, no selector, the
      `pre-install,pre-upgrade` hook annotations and weight `-193`, and `BASELINE_CONTROLLER` before `BASELINE_ORIGIN`
- [x] 1.3 Verify with `helm template` that a satellite renders the stub (and the controller namespace when set) and no
      ClusterIP Service named `tenant-manager`, and that a baseline renders the reverse

## 2. No routes from a satellite

Requirement: No routes are published from a satellite

- [x] 2.1 Add `(empty .Values.BASELINE_ORIGIN)` to the guard of `templates/httproute.yaml`
- [x] 2.2 Check `BASELINE_ORIGIN` in `RegisterGatewayRoutes` and return before building a registrar when it is set; cover
      both branches with a unit test that swaps the registrar for a recording one
- [x] 2.3 Export `BASELINE_ORIGIN` in `templates/deployment.yaml`; verify with `helm template` that the container gets it

## 3. Workload in a satellite

Requirement: The workload still runs in a satellite

- [x] 3.1 Confirm with `helm template` that a satellite still renders the Deployment, the tenant mount and the
      `config-server` Service

## 4. Documentation

- [x] 4.1 Add a baseline/satellite section to `core-legacy-api/docs/07-tenant-manager-read-api.md`: the `ExternalName`
      stub, its hook, the names it resolves to, and the fact that no route is published from a satellite

## 5. Verification

- [x] 5.1 `helm template` across the four combinations (Core/Istio x baseline/satellite): the expected Services, route
      resources only in a baseline, no `Mesh` anywhere
- [x] 5.2 `helm lint` passes
- [x] 5.3 `go build ./...` and `go test ./tenant/...` pass

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-composite-topology` once the review is satisfied.
