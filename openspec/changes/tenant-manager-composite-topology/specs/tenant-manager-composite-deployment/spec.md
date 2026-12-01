# Spec Delta

## ADDED Requirements

### Requirement: Baseline renders the tenant-manager Service and routes

When `BASELINE_ORIGIN` is empty the chart SHALL render the `tenant-manager` Service on port 8080 and expose the read API
as `tenant-manager-gateway-routes` specifies: three route types registered with control-plane in Core mode, or three
`HTTPRoute` resources in Istio mode.

#### Scenario: Baseline Service

- **WHEN** the chart is rendered with no `BASELINE_ORIGIN`
- **THEN** `Service/tenant-manager` SHALL be a ClusterIP Service selecting the `core-legacy-api` pods

#### Scenario: Baseline routes

- **WHEN** the chart is rendered on a baseline
- **THEN** the Istio route set SHALL render when `SERVICE_MESH_TYPE=Istio`
- **AND** the process SHALL register the three routes when `SERVICE_MESH_TYPE=Core`

### Requirement: Satellite resolves tenant-manager to the baseline

When `BASELINE_ORIGIN` is set the chart SHALL render only an `ExternalName` Service named `tenant-manager` on port 8080,
whose `externalName` is `tenant-manager.<BASELINE_CONTROLLER>.svc.cluster.local` when `BASELINE_CONTROLLER` is set and
`tenant-manager.<BASELINE_ORIGIN>.svc.cluster.local` otherwise.

#### Scenario: Alias to the baseline origin

- **WHEN** the chart is rendered with `BASELINE_ORIGIN=baseline-origin` and no `BASELINE_CONTROLLER`
- **THEN** `Service/tenant-manager` SHALL be of type `ExternalName` with
  `externalName: tenant-manager.baseline-origin.svc.cluster.local`
- **AND** it SHALL have no selector

#### Scenario: Controller namespace takes precedence

- **WHEN** the chart is rendered with both `BASELINE_ORIGIN` and `BASELINE_CONTROLLER` set
- **THEN** `externalName` SHALL point at the `BASELINE_CONTROLLER` namespace

#### Scenario: Created before the release

- **WHEN** the chart is installed or upgraded with `BASELINE_ORIGIN` set
- **THEN** the stub SHALL be a Helm hook with `helm.sh/hook: pre-install,pre-upgrade`,
  `helm.sh/hook-weight: "-193"` and `helm.sh/hook-delete-policy: before-hook-creation`

#### Scenario: No local ClusterIP Service

- **WHEN** the chart is rendered with `BASELINE_ORIGIN` set
- **THEN** no ClusterIP Service named `tenant-manager` SHALL be rendered

### Requirement: No routes are published from a satellite

On a satellite the chart SHALL render no `HTTPRoute`, and the process SHALL skip route registration entirely, because the
tenant API belongs to the baseline.

#### Scenario: Istio satellite renders no routes

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio` and `BASELINE_ORIGIN` set
- **THEN** the output SHALL contain no `HTTPRoute`

#### Scenario: Core satellite registers nothing

- **WHEN** the process starts with `BASELINE_ORIGIN` set
- **THEN** it SHALL NOT build a route registrar or call control-plane

#### Scenario: Satellite awareness comes from the environment

- **WHEN** the chart renders the Deployment with `BASELINE_ORIGIN` set
- **THEN** the container SHALL receive `BASELINE_ORIGIN` in its environment

### Requirement: The workload still runs in a satellite

The Deployment SHALL render on a satellite as on a baseline, because the same pods serve the Config Server API, and the
read API SHALL be answerable on the pod address in both modes.

#### Scenario: Deployment in a satellite

- **WHEN** the chart is rendered with `BASELINE_ORIGIN` set
- **THEN** the Deployment, the ConfigMap mount and the `config-server` Service SHALL still render

#### Scenario: Pod serves the read API

- **WHEN** a client calls the pod address directly on a satellite
- **THEN** the tenant endpoints SHALL answer from the mounted tenant list, empty if there is none
