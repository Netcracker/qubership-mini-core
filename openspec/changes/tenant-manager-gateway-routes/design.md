# Design: Gateway routes for the tenant-manager API

## Context

A Cloud Core service does not declare its gateway routes in a chart. It registers them with control-plane at startup
through the route registrar, and each mesh type gets what it needs:

- **Core**: `route-registration` posts the routes to control-plane, which owns the route state of the gateways.
  `RouteType` encodes the gateway groups: `Public` = public + private + internal, `Private` = private + internal,
  `Internal` = internal only. This is what tenant-manager's Java `@Route` annotations do, and what site-management,
  maas-agent, dbaas-agent and paas-mediation call from their `runner.go`/`server.go`.
- **Istio**: `Register()` returns before sending anything (`mesh type is istio; skip routes registration`), so those
  services render `HTTPRoute` resources in the chart instead. tenant-manager renders
  `annotations-httproutes.yaml` and `source-code-httproutes.yaml`; site-management renders `routes.yaml`.

## Decisions

### The platform mechanism, not declarative Mesh resources

Options considered:

1. Register through `qubership-core-lib-go-rest-utils/v2/route-registration`, and render `HTTPRoute` for Istio. Chosen:
   it is what tenant-manager and the other Cloud Core services do, and the registrar's route types are the same model
   tenant-manager's annotations express.
2. Hand-written `core.netcracker.com` `Mesh`/`RouteConfiguration` CRs for Core, `HTTPRoute` for Istio. Rejected: Core
   routing already belongs to control-plane, a CR duplicates that state for one service, and matching the CRD's fields
   means inventing values the service does not know - a route `version`, a `tlsEndpoint`, a cluster name - which the
   registrar derives from the deployment instead. No Cloud Core service declares its own API this way; the CRD is used
   for platform-level routing (access-control's gateways, BSS routing) and not as a substitute for registration.
3. Routes in the deployment configuration. Rejected: the Service and the tenant mount live in the chart, so the routes
   should ship with the service that owns them.

### Routes follow tenant-manager's controllers

tenant-manager declares one route type per v4 controller:

| Path | Controller | `RouteType` | Gateways |
|------|------------|-------------|----------|
| `/api/v4/tenant-manager` | `TenantManagerInternalController` | `INTERNAL` | internal |
| `/api/v4/tenant-manager/manage` | `TenantManagerPrivateController` | `PRIVATE` | private + internal |
| `/api/v4/tenant-manager/registration` | `TenantManagerPublicController` | `PUBLIC` | public + private + internal |

`routes` in `tenant/routes.go` reproduces the three, with `From` equal to `To`: the gateway path is the service path, so
no rewrite is
needed. The registrar merges them per gateway, which produces exactly the coverage in the table without duplicate paths
on one gateway.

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
`PUBLIC` and `PRIVATE` also serve through them - the same reason the registrar adds those gateways in Core mode.

Backends are `{group: "", kind: Service, name: tenant-manager, port: 8080, weight: 1}`, i.e. the Service the chart
renders, not the Deployment name.

### `SERVICE_MESH_TYPE` is a value and an environment variable

The chart value selects which template set is rendered; the same value must reach the process, because the registrar
reads `SERVICE_MESH_TYPE` from the environment and defaults to Core when it is absent. Without the env var an Istio
deployment would post routes to a control-plane that does not exist. `templates/deployment.yaml` therefore exports it,
as site-management's Deployment does.

### tenant-manager Service

The chart creates `Service/tenant-manager` on port 8080 with the same selector as `Service/config-server`, so a client
that hardcodes `http://tenant-manager:8080` (maas-agent's default) resolves to the `core-legacy-api` pods. Both route
mechanisms use it as the backend, so the gateway and direct callers share one name for the API. Its behavior on a
composite satellite is specified by `../tenant-manager-composite-topology`.

## Trade-offs

- [Core mode now calls control-plane at startup and retries until it answers.] -> Accepted: it is the platform's
  standard startup path for every Cloud Core service, and the deployment has control-plane by definition. Istio mode
  makes no call, and a satellite skips registration.
- [The `version` of the registered route configuration is empty unless the deployment sets `deployment.version`.] ->
  Accepted: the registrar derives it from the deployment (`deployment.version`, then `openshift.service.name`), and every
  other service registers the same way; control-plane applies an empty version to the active one.

## Open questions

| Question | Owner |
|----------|-------|
| Which deployment config owns these routes if the release is installed outside this chart? | Deployment owner |
