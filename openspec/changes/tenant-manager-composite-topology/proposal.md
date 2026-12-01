# Proposal: The tenant-manager API in a composite satellite

Jira: CPCAP-17119

## Why

tenant-manager is deployed on a baseline only. In a composite satellite its chart renders no workload and, for the name
`tenant-manager`, only an `ExternalName` Service pointing into the baseline namespace: one tenant-manager serves the
whole composite, and satellites reach it across namespaces by that name.

`core-legacy-api` is deployed in every namespace, because it also serves the Config Server API, and its chart renders the
`tenant-manager` Service and the read API unconditionally. In a satellite it would replace the alias to the baseline with
a local ClusterIP Service, register gateway routes for the local API, and answer from a tenant list the deployer does not
create in that namespace: an empty list, `404` for every lookup, and green probes.

## What Changes

- **Baseline** (`BASELINE_ORIGIN` empty): unchanged - the `tenant-manager` Service, the routes and the read API, as
  `../tenant-manager-gateway-routes` specifies.
- **Satellite** (`BASELINE_ORIGIN` set): the chart SHALL render only an `ExternalName` Service named `tenant-manager`
  pointing at `tenant-manager.<BASELINE_CONTROLLER, otherwise BASELINE_ORIGIN>.svc.cluster.local`, created as a
  `pre-install,pre-upgrade` hook; SHALL render no `HTTPRoute`; and the process SHALL skip route registration.
- `BASELINE_ORIGIN` SHALL be exported to the process, which is how it knows it is a satellite.

The tenant list stays deployment-owned and optional in both modes: the chart neither renders nor requires the
`<SERVICE_NAME>-tenants` ConfigMap.

## Capabilities

### New Capabilities

- `tenant-manager-composite-deployment`: how the read API is exposed on a baseline and on a composite satellite - the
  Service kind, the route set, and the registration the process skips.

### Modified Capabilities

- none. The baseline behaviour stays as `tenant-manager-gateway-routes` describes it.

## Impact

- `core-legacy-api/helm-templates/core-legacy-api/templates/service.yaml`: the `tenant-manager` Service is baseline-only.
- New `templates/servicestub.yaml`: the satellite alias.
- `templates/httproute.yaml`: also guarded by an empty `BASELINE_ORIGIN`.
- `templates/deployment.yaml`: `BASELINE_ORIGIN` in the environment.
- `core-legacy-api-service/tenant/routes.go`: `Satellite()` and the skip, with a unit test.
- `core-legacy-api/docs/07-tenant-manager-read-api.md`: a baseline/satellite section.
