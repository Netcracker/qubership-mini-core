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

### Requirement: Core gateway route

With `SERVICE_MESH_TYPE=Core` the chart SHALL render a `core.netcracker.com/v1` resource of `kind: Mesh` and
`subKind: RouteConfiguration` that attaches to `internal-gateway-service` and forwards the matching paths to the
`config-server` Service on port 8080.

#### Scenario: Core route rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Core`
- **THEN** the output SHALL contain a `Mesh` resource with `subKind: RouteConfiguration`
- **AND** its `gateways` SHALL include `internal-gateway-service`
- **AND** its destination SHALL be cluster `config-server`, endpoint `http://config-server:8080`

#### Scenario: Tenant-manager prefix matched

- **WHEN** the Core route rules are inspected
- **THEN** they SHALL match the prefix `/api/v4/tenant-manager`

### Requirement: Istio gateway route

With `SERVICE_MESH_TYPE=Istio` the chart SHALL render a `gateway.networking.k8s.io/v1` `HTTPRoute` whose parent is the
`internal-gateway-service` Service and whose backend is the `config-server` Service on port 8080.

#### Scenario: Istio route rendered

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Istio`
- **THEN** the output SHALL contain an `HTTPRoute`
- **AND** its `parentRefs` SHALL be `{group: "", kind: Service, name: internal-gateway-service}` without a port
- **AND** its backend SHALL be `{group: "", kind: Service, name: config-server, port: 8080}`

#### Scenario: Tenant-manager prefix matched

- **WHEN** the Istio route rules are inspected
- **THEN** they SHALL match the `PathPrefix /api/v4/tenant-manager`

### Requirement: Route covers the watch endpoint

The single `/api/v4/tenant-manager` prefix SHALL cover every endpoint under it, including
`/api/v4/tenant-manager/watch`, so no per-endpoint rule is required and a later WebSocket endpoint needs no route change.

#### Scenario: Watch path is under the route

- **WHEN** the rendered route rules are inspected
- **THEN** the `/api/v4/tenant-manager` prefix SHALL also match `/api/v4/tenant-manager/watch/...`
