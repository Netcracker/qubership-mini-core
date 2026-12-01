# Design: Gateway routes for the tenant-manager API

## Technical approach

The chart gets two small template files, each guarded by `SERVICE_MESH_TYPE`; no Go code changes, no new dependency and
no startup side effect. They render tenant-manager's three route groups (internal, private, public) and send traffic to
the `tenant-manager` Service on port 8080, which selects the `core-legacy-api` pods. The existing `config-server`
Service stays for the Config Server API.

## Decisions

### Declarative custom resources, not the route-registration library

Options considered:

1. `qubership-core-lib-go-rest-utils/route-registration` at startup. Rejected: `Register()` returns early when
   `SERVICE_MESH_TYPE=ISTIO`, so Istio still needs an `HTTPRoute`; it also adds a Control Plane dependency and a startup
   failure mode to a service that is otherwise passive.
2. Routes in the deployment configuration instead of the chart. Rejected: the Service and the tenant mount live in the
   chart, and the environment that removes tenant-manager should get its replacement routes with the service itself.
3. Chart custom resources for both mesh types. Chosen: declarative, reviewable, no application change, and the same
   pattern other Cloud Core charts use.

### Mesh type selection

`SERVICE_MESH_TYPE` is added to `values.yaml` with default `Core` and to `values.schema.json` with the enum
`Core` / `Istio`. The default keeps existing Core deployments working; an Istio environment sets it explicitly, as it
already does for tenant-manager, site-management and the agents.

Each template is guarded so a cluster never receives a resource whose CRD it lacks: a `core.netcracker.com` `Mesh` on an
Istio-only cluster, or an `HTTPRoute` on a Core-only cluster, would fail the release.

### Tenant-manager Service

The chart creates `Service/tenant-manager` on port 8080 with the same selector as `Service/config-server`, so a client
that hardcodes `http://tenant-manager:8080` (maas-agent's default) resolves to the `core-legacy-api` pods. Both route
sets use it as the backend, so the gateway and direct callers share one name for the API.

The name is the one the old release used. The old tenant-manager release must be removed before this chart is installed,
otherwise the install fails on the existing Service. Removing it also removes its routes, which these templates
replace.

### Core route

```yaml
apiVersion: core.netcracker.com/v1
kind: Mesh
subKind: RouteConfiguration
spec:
  gateways: [ "internal-gateway-service" ]
  virtualServices:
    - name: internal-gateway-service
      hosts: [ "*" ]
      routeConfiguration:
        version: <chart version>
        routes:
          - destination:
              cluster: tenant-manager
              endpoint: http://tenant-manager:8080
            rules:
              - match:
                  prefix: /api/v4/tenant-manager
```

This mirrors `access-control`'s `ac-internal-gateway-mesh-routes`. The destination is the `tenant-manager` Service, not
the Deployment name, so traffic reaches a ready pod through the Service. `version` uses `.Chart.Version` because the
chart has no `DEPLOYMENT_VERSION` value; it only needs to change with the release for blue-green bookkeeping.

The same CR is rendered three times: on `internal-gateway-service` with the `/api/v4/tenant-manager` prefix, on
`private-gateway-service` with `/api/v4/tenant-manager/manage` and `/api/v4/tenant-manager/registration`, and on
`public-gateway-service` with `/api/v4/tenant-manager/registration`.

Labels carry `deployer.cleanup/allow: "true"`, the deployment session id and `app.kubernetes.io/processed-by-operator:
core-operator`, like the other Mesh CRs in the platform.

### Istio route

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
spec:
  parentRefs:
    - group: ''
      kind: Service
      name: internal-gateway-service
  rules:
    - matches:
        - path:
            type: PathPrefix
            value: /api/v4/tenant-manager
      backendRefs:
        - group: ''
          kind: Service
          name: tenant-manager
          port: 8080
```

The platform rule for mesh/internal routes is a Service parentRef with no port: the internal fallback route of
`qubership-core-mesh-config` is created that way and shadows routes to the same Service that set a port. No `hostnames`
are set, so every host that reaches the internal gateway matches.

The same shape is rendered three times: parent Service `internal-gateway-service` with the broad prefix, parent Gateway
`private-gateway` with `/manage` and `/registration`, and parent Gateway `public-gateway` with `/registration`.

### One prefix for REST and watch

`/api/v4/tenant-manager` is a prefix of `/api/v4/tenant-manager/watch`, so a single rule also covers the WebSocket
upgrade once the watch change lands. A gateway must forward `Connection: Upgrade`; Envoy does by default, and the
`/watch` change has an end-to-end check for it.

### Gateway choice follows tenant-manager's route types

tenant-manager registers its controllers as `INTERNAL`, `PRIVATE` and `PUBLIC`:

| Path | Route type | Gateways |
|------|------------|----------|
| `/api/v4/tenant-manager` (including `assets` and `watch`) | `INTERNAL` | internal |
| `/api/v4/tenant-manager/manage` | `PRIVATE` | private + internal |
| `/api/v4/tenant-manager/registration` | `PUBLIC` | public + private + internal |

The chart reproduces that coverage. The public registration route is not optional: domain-resolver-frontend builds
`/api/v4/tenant-manager/registration/tenants?dns=...` behind the public gateway. The private `manage` route keeps the
tenant-administration path on the private gateway, as before. The internal route is a broad prefix, so it already covers
the private and public paths on the internal gateway.

## Rejected alternatives

- **Go route-registration library.** Core only, startup dependency, and still an `HTTPRoute` for Istio.
- **Mesh route only.** Fails on Istio clusters, where core-operator and the `core.netcracker.com` CRDs are absent.
- **HTTPRoute only.** Fails on Core clusters and is inert without Gateway API controllers.
- **Routing from the deployment values.** Splits the API contract from the chart that renders the Service and the tenant
  mount.

## Open questions

| Question | Owner |
|----------|-------|
| Which deployment config owns these routes if the release is installed outside this chart? | Deployment owner |
