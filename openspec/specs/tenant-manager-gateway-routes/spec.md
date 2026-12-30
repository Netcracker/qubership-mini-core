# tenant-manager-gateway-routes Specification

## Purpose

Publishes the tenant-manager API to the platform gateways in both mesh types: the `tenant-manager` Service direct
consumers resolve, the Core route set as declarative `Mesh` resources, the Istio route set as `HTTPRoute`s, and the
deployment version recorded on the Core routes.

## Requirements

### Requirement: Mesh type selection

The chart SHALL select the routing mechanism through the `SERVICE_MESH_TYPE` value, which SHALL accept `Core` and
`Istio`, SHALL default to `Core`, and SHALL also be exported to the process environment, as tenant-manager's chart does.

#### Scenario: Default is Core

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and without `SERVICE_MESH_TYPE`
- **THEN** the Deployment SHALL carry `SERVICE_MESH_TYPE=Core`, the Core route set SHALL be rendered and no `HTTPRoute`
  SHALL be rendered

#### Scenario: Istio selected

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and `SERVICE_MESH_TYPE=Istio`
- **THEN** the Deployment SHALL carry `SERVICE_MESH_TYPE=Istio` and the Istio route set SHALL be rendered

#### Scenario: Invalid value rejected

- **WHEN** the chart is rendered with a `SERVICE_MESH_TYPE` other than `Core` or `Istio`
- **THEN** schema validation SHALL reject the release

### Requirement: Tenant-manager Service

In declarative tenant mode (`DECLARATIVE_TENANT_ENABLED=true`, see `../tenant-manager-declarative-mode`) and on a
baseline deployment the chart SHALL create a `tenant-manager` Service on port 8080 with the same pod selector as
`config-server`, so a consumer that resolves `http://tenant-manager:8080` reaches the `core-legacy-api` pods.

#### Scenario: Service rendered

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true`
- **THEN** it SHALL contain `Service/tenant-manager` with port and target port 8080
- **AND** its selector SHALL match the `core-legacy-api` pods

#### Scenario: Direct consumer resolves the name

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and a client calls
  `http://tenant-manager:8080/api/v4/tenant-manager/manage/tenants`
- **THEN** the request SHALL reach the `core-legacy-api` pods

### Requirement: Core mesh routes

In declarative tenant mode (`DECLARATIVE_TENANT_ENABLED=true`) and with `SERVICE_MESH_TYPE=Core` the chart SHALL declare
three `core.netcracker.com/v1` `Mesh` resources with `subKind: RouteConfiguration`, one per gateway, and core-operator
SHALL reconcile them into Control Plane. The process SHALL register no route: `/api/v4/tenant-manager` as internal,
`/api/v4/tenant-manager/manage` and `/api/v4/tenant-manager/registration` as private,
`/api/v4/tenant-manager/registration` as public.

#### Scenario: One resource per gateway

- **WHEN** the chart is rendered with `SERVICE_MESH_TYPE=Core` and `DECLARATIVE_TENANT_ENABLED=true`
- **THEN** the output SHALL contain three `Mesh` resources labelled `app.kubernetes.io/processed-by-operator:
  core-operator`
- **AND** their gateways SHALL be `internal-gateway-service`, `private-gateway-service` and `public-gateway-service`

#### Scenario: Internal route

- **WHEN** the internal `Mesh` resource is inspected
- **THEN** its single rule SHALL match `prefix /api/v4/tenant-manager`

#### Scenario: Private route

- **WHEN** the private `Mesh` resource is inspected
- **THEN** its rules SHALL match `prefix /api/v4/tenant-manager/manage` and `prefix /api/v4/tenant-manager/registration`

#### Scenario: Public route

- **WHEN** the public `Mesh` resource is inspected
- **THEN** its rules SHALL match `prefix /api/v4/tenant-manager/registration`

#### Scenario: Destination is the tenant-manager Service

- **WHEN** any Core route is inspected
- **THEN** its destination SHALL be `cluster: tenant-manager` and `endpoint: http://tenant-manager:8080`
- **AND** every rule SHALL set `allowed: true`

#### Scenario: No route custom resources rendered for Istio

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and `SERVICE_MESH_TYPE=Istio`
- **THEN** the output SHALL contain no `Mesh` resource

### Requirement: The tenant-manager Service name is fixed

The Service that serves the tenant-manager API, the Core route endpoints and the Istio route backends SHALL all use the
literal `tenant-manager`, because that is the alias direct consumers already resolve and the name the old release used.
It SHALL NOT follow `DEPLOYMENT_RESOURCE_NAME`, which the deployment pipeline sets to the release's own resource name
(`core-legacy-api-v1`), and which would rename the alias away from its consumers.

#### Scenario: Alias survives a versioned release

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and
  `DEPLOYMENT_RESOURCE_NAME=core-legacy-api-v1`, once with `SERVICE_MESH_TYPE=Core` and once with
  `SERVICE_MESH_TYPE=Istio`
- **THEN** the Service SHALL still be named `tenant-manager`
- **AND** every Core endpoint SHALL still be `http://tenant-manager:8080`
- **AND** every Istio backend SHALL still be `name: tenant-manager`

### Requirement: Deployment version on the Core routes

The Core route configuration SHALL carry `DEPLOYMENT_VERSION`, the value the deployment pipeline sets, in the `version`
field that Control Plane ties routes to during blue-green deployment.

#### Scenario: Version passed through

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true`, `SERVICE_MESH_TYPE=Core` and
  `DEPLOYMENT_VERSION=v1`
- **THEN** each `Mesh` resource SHALL carry `routeConfiguration.version: v1`

### Requirement: Istio gateway routes

In declarative tenant mode (`DECLARATIVE_TENANT_ENABLED=true`) and with `SERVICE_MESH_TYPE=Istio` the chart SHALL render
three `gateway.networking.k8s.io/v1` `HTTPRoute` resources covering the same three route types, each with the
`tenant-manager` Service on port 8080 as its backend.

#### Scenario: Internal route

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and `SERVICE_MESH_TYPE=Istio`
- **THEN** the internal `HTTPRoute` SHALL have the parentRef
  `{group: "", kind: Service, name: internal-gateway-service}`
- **AND** its rule SHALL match `PathPrefix /api/v4/tenant-manager`

#### Scenario: Private route

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and `SERVICE_MESH_TYPE=Istio`
- **THEN** the private `HTTPRoute` SHALL have the parentRefs `Gateway/private-gateway` and
  `Service/internal-gateway-service`
- **AND** its rule SHALL match `PathPrefix /api/v4/tenant-manager/manage`

#### Scenario: Public route

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and `SERVICE_MESH_TYPE=Istio`
- **THEN** the public `HTTPRoute` SHALL have the parentRefs `Gateway/public-gateway`, `Gateway/private-gateway` and
  `Service/internal-gateway-service`
- **AND** its rule SHALL match `PathPrefix /api/v4/tenant-manager/registration`

#### Scenario: Every route uses the tenant-manager Service

- **WHEN** the chart is rendered on a baseline with `DECLARATIVE_TENANT_ENABLED=true` and `SERVICE_MESH_TYPE=Istio`,
  and any rendered route is inspected
- **THEN** its backend SHALL be `{group: "", kind: Service, name: tenant-manager, port: 8080}`

### Requirement: Route covers the watch endpoint

The `/api/v4/tenant-manager` route SHALL cover every endpoint under it, including `/api/v4/tenant-manager/watch`, so the
WebSocket endpoint needs no route of its own.

#### Scenario: Watch path is under the route

- **WHEN** the internal Core route or the internal `HTTPRoute` is inspected
- **THEN** `/api/v4/tenant-manager/watch` SHALL match the `/api/v4/tenant-manager` prefix
