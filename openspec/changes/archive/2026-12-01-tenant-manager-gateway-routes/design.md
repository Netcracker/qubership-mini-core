# Design: Gateway routes for the tenant-manager API

## Context

A Cloud Core service exposes its API through the platform gateways, and each mesh type gets its routes differently:

- **Core**: routes live in control-plane. A service either posts them at startup through the route registrar
  (`route-registration`), or the chart declares `core.netcracker.com/v1` `Mesh` resources with
  `subKind: RouteConfiguration` that core-operator reconciles. tenant-manager's Java `@Route` annotations are the first
  form; `lead-management-core-service`, `permissions-manager-be` and the mesh test services use the second.
- **Istio**: `HTTPRoute` resources in the chart. tenant-manager renders `annotations-httproutes.yaml` and
  `source-code-httproutes.yaml`; site-management renders `routes.yaml`.

## Decisions

### Declarative `Mesh` resources, not the route registrar

Options considered:

1. Register through `qubership-core-lib-go-rest-utils/v2/route-registration` at startup, and render `HTTPRoute` for
   Istio. Rejected after use: it splits one route set across two mechanisms with different owners - Go code for Core,
   Helm for Istio - so the two can drift, the chart alone no longer describes what the gateways expose, and the
   registrar registers the *microservice* URL (`http://core-legacy-api:8080`) rather than the `tenant-manager` Service
   that consumers and the Istio backends use.
2. Hand-written `core.netcracker.com` `Mesh`/`RouteConfiguration` CRs for Core, `HTTPRoute` for Istio. Chosen: the
   whole route set is declared once, in the chart, per mesh type, and nothing registers at runtime.
3. Routes in the deployment configuration. Rejected: the Service and the tenant mount live in the chart, so the routes
   should ship with the service that owns them.

The accepted form is the one access-control and BSS charts use: three `Mesh` resources, one per gateway, labelled
`app.kubernetes.io/processed-by-operator: core-operator`, whose `spec` is the same object the registrar posts to
`POST /api/v3/routes`.

### Routes follow tenant-manager's controllers

tenant-manager declares one route type per v4 controller:

| Path | Controller | `RouteType` | Gateways |
|------|------------|-------------|----------|
| `/api/v4/tenant-manager` | `TenantManagerInternalController` | `INTERNAL` | internal |
| `/api/v4/tenant-manager/manage` | `TenantManagerPrivateController` | `PRIVATE` | private + internal |
| `/api/v4/tenant-manager/registration` | `TenantManagerPublicController` | `PUBLIC` | public + private + internal |

Core route configuration is per gateway, so the three types become three resources:

| Resource | `gateways` | Prefixes |
|----------|------------|----------|
| `-tenant-manager-internal-routes` | `internal-gateway-service` | `/api/v4/tenant-manager` |
| `-tenant-manager-private-routes` | `private-gateway-service` | `/api/v4/tenant-manager/manage`, `/api/v4/tenant-manager/registration` |
| `-tenant-manager-public-routes` | `public-gateway-service` | `/api/v4/tenant-manager/registration` |

The gateway path is the service path, so no `prefixRewrite` is needed. Every rule sets `allowed: true` explicitly
instead of relying on the CRD default.

The internal route is the broad `/api/v4/tenant-manager` prefix, so it also covers `manage`, `registration`, `assets` and
`/watch` on the internal gateway, as tenant-manager's internal controller does.

### Istio routes copied from tenant-manager

`templates/httproute.yaml` renders three `HTTPRoute` resources with tenant-manager's parent structure:

| Resource | `parentRefs` | Path |
|----------|--------------|------|
| internal | `{group: "", kind: Service, name: internal-gateway-service}` | `PathPrefix /api/v4/tenant-manager` |
| private | `Gateway/private-gateway` + `Service/internal-gateway-service` | `PathPrefix /api/v4/tenant-manager/manage` |
| public | `Gateway/public-gateway` + `Gateway/private-gateway` + `Service/internal-gateway-service` | `PathPrefix /api/v4/tenant-manager/registration` |

The internal gateway is a Service, not a Gateway, and needs no port in the parentRef; that is how tenant-manager and
`qubership-core-mesh-config` address it. The private and public routes list the broader gateways as parents because
`PUBLIC` and `PRIVATE` also serve through them.

Backends are `{group: "", kind: Service, name: tenant-manager, port: 8080, weight: 1}`.

### `SERVICE_MESH_TYPE` is a value and an environment variable

The chart value selects which template set is rendered, and the same value is exported to the process, as
tenant-manager's chart does, so anything that inspects the mesh type of a running pod finds it. No route depends on it
at runtime.

### One fixed name: `tenant-manager`

`tenant-manager` is the alias direct consumers resolve (maas-agent's default) and the name the old release used. It is
written literally into the Service, the Core `endpoint` and the Istio `backendRefs`, and deliberately not taken from
`DEPLOYMENT_RESOURCE_NAME`: the pipeline sets that value to the release's own resource name - `core-legacy-api-v1` in
Cloud Core - so following it would rename the alias away from every consumer.

### Route `version`

`DEPLOYMENT_VERSION` fills `routeConfiguration.version`, the field control-plane uses to tie routes to a deployment during
blue-green; the pipeline sets it (`v1` in Cloud Core). Empty, the chart's default, is what the runtime registrar sent,
because the Deployment does not export `deployment.version`.

### Tenant-manager Service

The chart creates `Service/tenant-manager` on port 8080 with the same selector as `Service/config-server`, so a client
that hardcodes `http://tenant-manager:8080` (maas-agent's default) resolves to the `core-legacy-api` pods. Both route
mechanisms use it as their destination, so the gateway and direct callers share one name for the API. Its behavior on a
composite satellite is specified by `../tenant-manager-composite-topology`.

## Trade-offs

- [Routes appear when the deployer applies the CRs and core-operator reconciles, not when the pod starts.] -> Accepted:
  both happen within the same rollout, and the chart now states the routes it ships instead of a process registering
  them on the side.
- [A deploy that filters unknown kinds would ship no routes, and the pod would not notice.] -> Accepted: the CRs are
  part of the standard Cloud Core chart contract, and every other service that uses them has the same property.
- [The CRD fields are ours to fill in (`version`, `cluster`, `endpoint`) instead of being derived by the registrar.] ->
  Accepted: `cluster` and `endpoint` name the `tenant-manager` Service that the Istio routes already use, which removes
  an asymmetry rather than adding one, and `version` carries the pipeline's `DEPLOYMENT_VERSION`.

## Open questions

| Question | Owner |
|----------|-------|
| Which deployment config owns these routes if the release is installed outside this chart? | Deployment owner |
