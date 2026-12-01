## ADDED Requirements

### Requirement: Mesh type selection

The chart SHALL select the routing mechanism through the `SERVICE_MESH_TYPE` value, which SHALL accept `Core` and
`Istio`, SHALL default to `Core`, and SHALL also be exported to the process environment, because the route registrar
reads it from there.

#### Scenario: Default is Core

- **WHEN** the chart is rendered without `SERVICE_MESH_TYPE`
- **THEN** the Deployment SHALL carry `SERVICE_MESH_TYPE=Core` and no `HTTPRoute` SHALL be rendered

#### Scenario: Istio selected

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the Deployment SHALL carry `SERVICE_MESH_TYPE=Istio` and the Istio route set SHALL be rendered

#### Scenario: Invalid value rejected

- **WHEN** the chart is rendered with a `SERVICE_MESH_TYPE` other than `Core` or `Istio`
- **THEN** schema validation SHALL reject the release

### Requirement: Tenant-manager Service

On a baseline deployment the chart SHALL create a `tenant-manager` Service on port 8080 with the same pod selector as
`config-server`, so a consumer that resolves `http://tenant-manager:8080` reaches the `core-legacy-api` pods.

#### Scenario: Service rendered

- **WHEN** the chart is rendered on a baseline
- **THEN** it SHALL contain `Service/tenant-manager` with port and target port 8080
- **AND** its selector SHALL match the `core-legacy-api` pods

#### Scenario: Direct consumer resolves the name

- **WHEN** a client calls `http://tenant-manager:8080/api/v4/tenant-manager/manage/tenants`
- **THEN** the request SHALL reach the `core-legacy-api` pods

### Requirement: Core route registration

With `SERVICE_MESH_TYPE=Core` the process SHALL register three routes with control-plane at startup through the platform
route registrar, and the chart SHALL render no route resource: `/api/v4/tenant-manager` as internal,
`/api/v4/tenant-manager/manage` as private, `/api/v4/tenant-manager/registration` as public.

#### Scenario: Routes registered with their types

- **WHEN** the process starts with `SERVICE_MESH_TYPE=Core` on a baseline
- **THEN** it SHALL register the three paths with `From` equal to `To`
- **AND** their types SHALL be `Internal`, `Private` and `Public` respectively

#### Scenario: No route custom resources rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Core`
- **THEN** the output SHALL contain no `HTTPRoute` and no `Mesh` resource

#### Scenario: Istio registers nothing

- **WHEN** the process starts with `SERVICE_MESH_TYPE=Istio`
- **THEN** it SHALL NOT call control-plane, because the registrar skips registration for that mesh type

### Requirement: Istio gateway routes

With `SERVICE_MESH_TYPE=Istio` the chart SHALL render three `gateway.networking.k8s.io/v1` `HTTPRoute` resources covering
the same three route types, each with the `tenant-manager` Service on port 8080 as its backend.

#### Scenario: Internal route

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the internal `HTTPRoute` SHALL have the parentRef
  `{group: "", kind: Service, name: internal-gateway-service}`
- **AND** its rule SHALL match `PathPrefix /api/v4/tenant-manager`

#### Scenario: Private route

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the private `HTTPRoute` SHALL have the parentRefs `Gateway/private-gateway` and
  `Service/internal-gateway-service`
- **AND** its rule SHALL match `PathPrefix /api/v4/tenant-manager/manage`

#### Scenario: Public route

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the public `HTTPRoute` SHALL have the parentRefs `Gateway/public-gateway`, `Gateway/private-gateway` and
  `Service/internal-gateway-service`
- **AND** its rule SHALL match `PathPrefix /api/v4/tenant-manager/registration`

#### Scenario: Every route uses the tenant-manager Service

- **WHEN** any rendered route is inspected
- **THEN** its backend SHALL be `{group: "", kind: Service, name: tenant-manager, port: 8080}`

### Requirement: Route covers the watch endpoint

The `/api/v4/tenant-manager` route SHALL cover every endpoint under it, including `/api/v4/tenant-manager/watch`, so the
WebSocket endpoint needs no route of its own.

#### Scenario: Watch path is under the route

- **WHEN** the registered routes or the internal `HTTPRoute` are inspected
- **THEN** `/api/v4/tenant-manager/watch` SHALL match the `/api/v4/tenant-manager` prefix
