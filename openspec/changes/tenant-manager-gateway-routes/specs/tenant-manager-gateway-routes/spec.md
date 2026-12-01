## ADDED Requirements

### Requirement: Mesh type selection

The chart SHALL select the gateway route representation through the `SERVICE_MESH_TYPE` value, which SHALL accept
`Core` and `Istio` and SHALL default to `Core`. It SHALL render only the resources of the selected mesh type, so a
cluster never receives a custom resource whose CRD it does not have.

#### Scenario: Default is Core

- **WHEN** the chart is rendered without `SERVICE_MESH_TYPE`
- **THEN** the Core route set SHALL be rendered and the Istio route set SHALL NOT

#### Scenario: Istio selected

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the Istio route set SHALL be rendered and the Core route set SHALL NOT

#### Scenario: Invalid value rejected

- **WHEN** the chart is rendered with a `SERVICE_MESH_TYPE` other than `Core` or `Istio`
- **THEN** schema validation SHALL reject the release

### Requirement: Tenant-manager Service

The chart SHALL create a `tenant-manager` Service on port 8080 with the same pod selector as `config-server`, so a
consumer that resolves `http://tenant-manager:8080` reaches the `core-legacy-api` pods.

#### Scenario: Service rendered

- **WHEN** the chart is rendered
- **THEN** it SHALL contain `Service/tenant-manager` with port and target port 8080
- **AND** its selector SHALL match the `core-legacy-api` pods

#### Scenario: Direct consumer resolves the name

- **WHEN** a client calls `http://tenant-manager:8080/api/v4/tenant-manager/manage/tenants`
- **THEN** the request SHALL reach the `core-legacy-api` pods

### Requirement: Core gateway routes

With `SERVICE_MESH_TYPE=Core` the chart SHALL render a `Mesh`/`RouteConfiguration` for each of tenant-manager's route
types: internal, private and public. Every destination SHALL be cluster `tenant-manager`, endpoint
`http://tenant-manager:8080`.

#### Scenario: Internal route rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Core`
- **THEN** the output SHALL contain a `Mesh`/`RouteConfiguration` with `gateways` including `internal-gateway-service`
- **AND** its rule SHALL match the prefix `/api/v4/tenant-manager`

#### Scenario: Private route rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Core`
- **THEN** the output SHALL contain a `Mesh`/`RouteConfiguration` with `gateways` including `private-gateway-service`
- **AND** its rules SHALL match `/api/v4/tenant-manager/manage` and `/api/v4/tenant-manager/registration`

#### Scenario: Public route rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Core`
- **THEN** the output SHALL contain a `Mesh`/`RouteConfiguration` with `gateways` including `public-gateway-service`
- **AND** its rule SHALL match `/api/v4/tenant-manager/registration`

### Requirement: Istio gateway routes

With `SERVICE_MESH_TYPE=Istio` the chart SHALL render three `gateway.networking.k8s.io/v1` `HTTPRoute` resources with the
same coverage, all pointing at the `tenant-manager` Service on port 8080.

#### Scenario: Internal route rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the internal `HTTPRoute` SHALL have parentRefs
  `{group: "", kind: Service, name: internal-gateway-service}` without a port
- **AND** its rule SHALL match `PathPrefix /api/v4/tenant-manager`

#### Scenario: Private route rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the private `HTTPRoute` SHALL have parentRefs `{group: "gateway.networking.k8s.io", kind: Gateway,
  name: private-gateway}`
- **AND** its rules SHALL match `/api/v4/tenant-manager/manage` and `/api/v4/tenant-manager/registration`

#### Scenario: Public route rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the public `HTTPRoute` SHALL have parentRefs `{group: "gateway.networking.k8s.io", kind: Gateway,
  name: public-gateway}`
- **AND** its rule SHALL match `/api/v4/tenant-manager/registration`

#### Scenario: Every route uses the tenant-manager Service

- **WHEN** any rendered route is inspected
- **THEN** its backend SHALL be `{group: "", kind: Service, name: tenant-manager, port: 8080}`

### Requirement: Route covers the watch endpoint

The single `/api/v4/tenant-manager` prefix SHALL cover every endpoint under it, including
`/api/v4/tenant-manager/watch`, so no per-endpoint rule is required and a later WebSocket endpoint needs no route change.

#### Scenario: Watch path is under the route

- **WHEN** the rendered route rules are inspected
- **THEN** the `/api/v4/tenant-manager` prefix SHALL also match `/api/v4/tenant-manager/watch/...`
