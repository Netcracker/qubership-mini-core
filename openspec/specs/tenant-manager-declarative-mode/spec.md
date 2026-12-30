# tenant-manager-declarative-mode Specification

## Purpose

Defines the `DECLARATIVE_TENANT_ENABLED` flag: on an environment whose tenants are declared by the deployment,
core-legacy-api serves the tenant-manager API and publishes its Service and routes; everywhere else it does nothing of
the kind and the original tenant-manager and site-management services keep the paths and the name.

## Requirements

### Requirement: The declarative tenant flag

The chart SHALL define `DECLARATIVE_TENANT_ENABLED` as a boolean value, SHALL default it to `false`, SHALL validate it in
`values.schema.json`, and SHALL export it to the process environment, where the process SHALL read it once at startup
through `configloader` as `declarative.tenant.enabled`.

#### Scenario: Default is legacy mode

- **WHEN** the chart is rendered without `DECLARATIVE_TENANT_ENABLED`
- **THEN** the value SHALL be `false` and the Deployment SHALL carry `DECLARATIVE_TENANT_ENABLED=false`

#### Scenario: Declarative mode selected

- **WHEN** the chart is rendered with `DECLARATIVE_TENANT_ENABLED=true`
- **THEN** the Deployment SHALL carry `DECLARATIVE_TENANT_ENABLED=true`

#### Scenario: Non-boolean value rejected

- **WHEN** the chart is rendered with a `DECLARATIVE_TENANT_ENABLED` value that is not a boolean
- **THEN** schema validation SHALL reject the release

### Requirement: The tenant API exists only in declarative mode

With the flag off the process SHALL NOT register any tenant endpoint and SHALL NOT start the tenant watcher, so every
tenant path answers `404`. With the flag on the process SHALL serve them exactly as `../tenant-manager-read-api` and
`../tenant-manager-watch` specify.

#### Scenario: Legacy mode serves nothing

- **WHEN** the process starts with `DECLARATIVE_TENANT_ENABLED=false`
- **THEN** none of these paths SHALL be registered and each SHALL answer `404`:
  - `GET /api/v4/tenant-manager/manage/tenants`
  - `GET /api/v4/tenant-manager/manage/tenants/{objectId}`
  - `GET /api/v4/tenant-manager/registration/tenants`
  - `GET /api/v4/tenant-manager/registration/tenants/{id}/name`
  - `/api/v4/tenant-manager/watch`
- **AND** no watcher SHALL be started

#### Scenario: Declarative mode serves the API

- **WHEN** the process starts with `DECLARATIVE_TENANT_ENABLED=true`
- **THEN** the four read paths and `/watch` SHALL answer as the read-API and watch changes specify

### Requirement: The chart publishes nothing tenant-related in legacy mode

With the flag off the chart SHALL render no `tenant-manager` Service, no satellite `ExternalName` stub, no Core `Mesh`
route resource and no Istio `HTTPRoute`, so that the legacy `tenant-manager` and `site-management` services keep the
`tenant-manager` name and the `/api/v4/tenant-manager` routes. With the flag on the chart SHALL render them as
`../tenant-manager-gateway-routes` and `../tenant-manager-composite-deployment` specify.

#### Scenario: Legacy mode renders no tenant object

- **WHEN** the chart is rendered with `DECLARATIVE_TENANT_ENABLED=false`
- **THEN** the output SHALL contain no `Service` named `tenant-manager`
- **AND** no `Mesh` resource and no `HTTPRoute`

#### Scenario: Declarative baseline

- **WHEN** the chart is rendered with `DECLARATIVE_TENANT_ENABLED=true` and no `BASELINE_ORIGIN`
- **THEN** the `tenant-manager` Service SHALL render
- **AND** the route set of the selected `SERVICE_MESH_TYPE` SHALL render

#### Scenario: Declarative satellite

- **WHEN** the chart is rendered with `DECLARATIVE_TENANT_ENABLED=true` and `BASELINE_ORIGIN` set
- **THEN** only the `ExternalName` stub SHALL render and no route resource
