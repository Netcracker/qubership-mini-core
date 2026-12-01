# Design: The tenant-manager API in a composite satellite

## Context

A composite platform copies the same set of charts into every satellite namespace. Charts tell a satellite from a
baseline by `BASELINE_ORIGIN`: the deployer sets it, with `BASELINE_CONTROLLER` when the baseline itself is a blue-green
composite structure, and leaves both empty on a baseline (`core-operator`'s `Composite` resource uses the same pair as
`originNamespace`/`controllerNamespace`).

tenant-manager gates every resource except one on `empty .Values.BASELINE_ORIGIN`: Deployment, ConfigMap, Secret,
ServiceAccount, HPA, PodMonitor, DBaaS policy and its `HTTPRoute`s. The exception is `servicestub.yaml`, an
`ExternalName` Service named `tenant-manager` behind the baseline. The stub carries
`helm.sh/hook: pre-install,pre-upgrade`, `hook-weight: -193` and `hook-delete-policy: before-hook-creation`, so the name
resolves before the release's own resources appear and is recreated on every upgrade.

`core-legacy-api` cannot copy the workload gate: its pods also serve the Config Server API, so the Deployment runs in a
satellite as well. Only the tenant-manager surface has to follow the baseline.

## Goals / Non-Goals

**Goals:**

- In a satellite, `tenant-manager:8080` SHALL reach the baseline's instance, exactly as it did with tenant-manager.
- In a satellite, the local process SHALL neither register gateway routes nor publish any.
- The baseline behaviour SHALL not change.

**Non-Goals:**

- Creating the tenants ConfigMap in either mode; the deployment owns it.
- Replicating tenant data into satellites, which would introduce a second authority for the composite's tenants.
- The Config Server API, which stays local in every namespace.

## Decisions

### D1. The stub is tenant-manager's, resource for resource

`templates/servicestub.yaml` copies tenant-manager's template: same name, port and target port, `type: ExternalName`,
`sessionAffinity: None`, the same hook annotations and weight, and `BASELINE_CONTROLLER` taking precedence over
`BASELINE_ORIGIN` in `externalName`. Deviating would change how the name resolves in a satellite.

Rejected: an `ExternalName` Service rendered as a normal release resource. Without the hook the alias appears only after
the rest of the release is applied, and other releases that resolve `tenant-manager` early would fail.

### D2. The Service is baseline-only

`templates/service.yaml` keeps `config-server` unconditional and renders `tenant-manager` only when `BASELINE_ORIGIN` is
empty, mirroring tenant-manager's `service.yaml`. On a satellite the stub is the only object with that name.

### D3. The process skips registration in a satellite

Core-mode routes are registered by the process, so the chart cannot suppress them with a template condition. The
Deployment exports `BASELINE_ORIGIN` and `tenant.Satellite()` makes `RegisterRoutes` return before it builds a registrar.
A satellite would otherwise register routes to a local API whose tenant list is empty, taking `/api/v4/tenant-manager`
away from the baseline on the satellite's own gateways.

Rejected: registering the same routes in every namespace. The routes would resolve to the local Service (the stub, on a
satellite), so every satellite's control-plane would carry a duplicate of the composite's route set, and any namespace
without the tenants file would answer empty.

### D4. No HTTPRoute in a satellite

`templates/httproute.yaml` gains `empty .Values.BASELINE_ORIGIN` to its guard, as tenant-manager's route templates have.
Istio route publication is the baseline's job.

### D5. The read API stays reachable on the pod

The handlers are mounted in every namespace, because the HTTP server is the same process. In a satellite they are
reachable by pod address only: the Service name resolves to the baseline and no route points at the pod. That is
deliberate - an operator can still call a pod directly while debugging, and no consumer resolves a pod address.

## Risks / Trade-offs

- [The stub points at a baseline release that may not exist in the namespace named by `BASELINE_ORIGIN`.] -> The DNS name
  simply does not resolve; the same failure tenant-manager's stub has, and the deployer owns the value.
- [The hook is not owned by the release, so `helm uninstall` leaves the stub behind.] -> Copied from tenant-manager
  deliberately; removing it with the release is not worth diverging from the template the platform already uses.
- [A satellite has no local fallback if the baseline is unavailable.] -> Inherited from the composite design: the tenant
  API is a baseline service.

## Open questions

| Question | Owner |
|----------|-------|
| Which deployment config sets `BASELINE_CONTROLLER` for a blue-green baseline? | Deployment owner |
