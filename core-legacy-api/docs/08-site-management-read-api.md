# Site-management read API

`core-legacy-api` serves the read-only part of the site-management API that its callers still use, so a deployment can
run without the site-management microservice. It serves the paths site-management itself served, under `/api/v1`, and
takes its data from files, the way the [tenant-manager read API](../core-legacy-api-service/tenant) does. Nothing is
written: no cluster routes, no database, no identity-provider calls, no mail.

The API exists only when `DECLARATIVE_TENANT_ENABLED` is `true`; see [Enabling](#enabling).

## Data

| Data | Source |
| --- | --- |
| Tenants: `externalId`, name, domain name, namespace | `tenants.json`, shared with the tenant-manager read API |
| Routes: which service is published on which host, for which tenant | `routes.json`, in the `tenants` ConfigMap |
| Common hosts, trusted for every tenant | `common-external-routes.json`, in the `tenant-manager-configs` ConfigMap |

Tenants are identified by `externalId`. The tenant-manager `objectId` does not exist.

`routes.json` is read on every request, so a change to the ConfigMap is served as soon as the kubelet publishes it. The
file is optional: without it every list is empty. A file that cannot be parsed makes the endpoints that need it answer
`500 {"error": ...}`. Routes without `id` or `host` are skipped with a warning.

The routes are read through a `RouteRepository` that `site/service` declares and `site/repository` implements. The
file-backed repository is the current source because the tenant-manager read API has no routes store yet; when it has one,
its store becomes the repository and the config files stop being read. The code is split into `site/controller`,
`site/service` and `site/repository`, with the model and settings in `site`. The controller only translates HTTP, the
service holds the rules and the repository owns the source.

```json
{
  "routes": [
    {"id": "public-gateway-service", "name": "Public Gateway",
     "host": "public-gateway.example.com"},
    {"id": "domain-resolver-frontend", "host": "drf.example.com", "path": "/ui",
     "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"}
  ]
}
```

| Field | Meaning |
| --- | --- |
| `id` | Service id. Required. |
| `name` | Name shown in the services list. Defaults to `id`. |
| `host` | Host of the route. Required. |
| `path` | Path of the route. Defaults to none. |
| `tenant` | `externalId` of the owning tenant. Without it the route is general and every tenant sees it. |

A tenant sees its own routes and the general ones. When both have the same `id` the tenant's route wins.

## Endpoints

Paths are relative to `/api/v1`. The gateways publish the API under `/api/v1/site-management`, and the service serves both
forms unchanged, so a gateway caller sends the prefixed path and a direct caller (a composite satellite, for example) sends
`/api/v1/...`.

| Endpoint | Answer |
| --- | --- |
| `GET /trusted-hosts` | `{"cloud-common": [hosts]}`: the general hosts and the hosts of `common-external-routes.json`. Per-tenant hosts are at `trusted-hosts/{tenantId}`. |
| `GET /trusted-hosts/{tenantId}` | `{"routes": [hosts]}`: the tenant's hosts, then the general ones. An unknown tenant answers `500`. |
| `GET /annotated-routes?tenantId=` | `[{"id", "name", "url"}]` for the tenant. `async` is the URL scheme, not `protocol`. `ignoreMissing=true` gives an unknown tenant the general services. No `tenantId` answers `400`, an unknown tenant `404`. |
| `GET /identity-provider-route?tenantId=` | One entry, `id` `identity-provider`, whose URL is the URL of `public-gateway-service`. Same parameters and errors as `annotated-routes`. |
| `GET /tenants/current/services` | Services for the tenant in the `Tenant` header, or the general ones without it. The scheme is the first `X-Forwarded-Proto` value. An unknown tenant answers `500` with a plain text body. The Control Panel reads `id` (`service-portal`, `shopping-portal`) and `url` from this list. |
| `GET /routes/{tenantId}` | The tenant's scheme: `tenantId` and `sites.default.<service id>: [host]`. `mergeGeneral=false` leaves the general routes out. An unknown tenant answers `404`. |
| `GET /tenants/current/service/name` | The service name of the tenant in the `Tenant` header, as a JSON string: `tenant-` and the tenant's name in lower case, at most 63 characters, as site-management generated it. `400` without the header, `500` for an unknown tenant. Also served as `/api/v4/tenant-manager/manage/tenants/current/service/name`. |
| `GET /openshift-routes` | Every route in the shape of a cluster route, with the tenant annotation (`GENERAL` for a general route), the name, the host and the path, and no `tls` block. |
| `GET /public-services` | Always `[]`. |

Error bodies are `{"error": "..."}`. URLs are `scheme://host/path/`; a route without a path is `scheme://host/`. The
default scheme is `CLOUD_PROTOCOL`, `https` when it is not set.

## What is not provided

Compared with site-management 2.13.1:

- Everything that writes: tenant registration, route create, update and delete, activate and deactivate, validation,
  cache reset and the redirect-URI sync to identity-provider. Under deploy-time tenants the operators own these.
- `annotated-routes-bulk`: its only caller was the tenant-manager microservice.
- The reads with no caller: `GET /routes` (all schemes), `GET /routes/{tenantId}/site` and `GET /search`. The only
  references were site-management's own README, integration tests and `policies.conf`; no descriptor, BSS-graph, cloud-admin
  or tenant-manager caller was found. Like any other path this API does not provide, they answer `404` with
  `{"error": "This site-management endpoint is not provided"}`.
- Any other GET under `/api/v1` also answers `404` with that body; without the catch-all, config-server's
  `/:application/:profile/:label` would answer `GET /api/v1/validate` with `200` and an empty environment.
- Several sites per tenant. There is one, `default`.
- Cluster discovery. `openshift-routes` lists the routes file, and its `namespace`, `name` and `namespaces` parameters
  are ignored. `public-services` has no cluster to read and is empty.
- Forwarding in a composite satellite. The satellite's `site-management` Service resolves to the baseline's, so a satellite's
  callers receive the baseline's answers, and the satellite keeps no tenant list of its own.
- Fields that no caller reads are not returned: the `description` of a service, the `tenants` list and the `tenant`
  key of per-tenant trusted hosts, the tenant name, domain name, namespaces, `active`, `tenantAdmin` and `serviceName` of a
  route scheme, and the service-id annotation and `spec.to` of a cluster route. Cluster routes keep `metadata.name`, because
  the cluster-route shape requires it. The round-trip fields of a route scheme come back only if the write endpoints that
  tenant-manager posted them to are added (Q-WRITE). The service `id` is returned because the Control Panel reads it.
- The `null` that site-management answered for an empty services list. Empty lists are `[]`.

## Access

There is no authorization. Every endpoint, here and in the tenant-manager read API, answers any caller: `permitAll`.
Site-management enforced `policies.conf` with an internal Keycloak middleware (an M2M or admin token for
`annotated-routes`, `identity-provider-route`, `public-services` and `openshift-routes`, named services for some writes),
and `core-legacy-api` runs with the open-source dummy security middleware, so it cannot. The answers are hosts, service
names and tenant ids that `trusted-hosts` and `routes` already gave to anyone, and nothing can be changed through the API.
That holds only while the API stays read-only: an endpoint that changes something needs authorization first.

## Enabling

`DECLARATIVE_TENANT_ENABLED` turns on this API and the tenant-manager read API together. The chart reads it as a boolean and
passes it to the service. Both APIs are off when it is `false`, which is the default.

| | `false` (default) | `true` |
| --- | --- | --- |
| Service | Neither API is registered; the tenant watcher does not start. | Both APIs are registered and the tenant file is watched. |
| `site-management` Service | Not rendered. | On a baseline it selects the `core-legacy-api` pods. On a satellite it is an `ExternalName` stub to the baseline. |
| Gateway routes | Not rendered. | Rendered on a baseline only, in the mesh that `SERVICE_MESH_TYPE` selects. A satellite renders no route. |
| Microservices | Installed from their own charts. | Not installed; their charts are left out of the deployment. |

The `tenant-manager` Service and its routes belong to the tenant-manager change, which renders them. This document covers only
`site-management`.

### Routes

The gateways publish the API under `/api/v1/site-management` and the service serves that path unchanged, so no route rewrites a
prefix. Routes send traffic to `site-management:8080`:

- **Istio** (`SERVICE_MESH_TYPE: Istio`): one `HTTPRoute` with the parentRefs `public-gateway`, `private-gateway` and
  `internal-gateway-service`.
- **Core** (`SERVICE_MESH_TYPE: Core`, the default): three `Mesh` resources with `subKind: RouteConfiguration`, one per gateway,
  which core-operator reconciles, as the tenant-manager chart does.

Both carry `/api/v1/site-management` on every gateway and the name alias `/api/v4/tenant-manager/manage/tenants/current/service/name`
on the public gateway. The tenant-manager routes cover the same alias path on the other gateways.

## Configuration

| Property | Environment variable | Default | Meaning |
| --- | --- | --- | --- |
| `declarative.tenant.enabled` | `DECLARATIVE_TENANT_ENABLED` | `false` | Registers this API and the tenant-manager read API |
| `site.routes.file` | `SITE_ROUTES_FILE` | `/etc/tenants/routes.json` | Path of the routes file |
| `site.common.file` | `SITE_COMMON_FILE` | `/etc/tenant-manager-configs/common-external-routes.json` | Path of the common hosts, from the `tenant-manager-configs` ConfigMap |
| `cloud.protocol` | `CLOUD_PROTOCOL` | `https` | Scheme of the URLs when a request does not name one |

The chart mounts the `tenants` ConfigMap at `/etc/tenants`, so `routes.json` is a second key of
that ConfigMap and needs no mount change.

The chart also renders the `tenant-manager-configs` ConfigMap and mounts it at `/etc/tenant-manager-configs`, holding the
common hosts under `common-external-routes.json`. Both volumes are optional: without them every list is empty.

With the flag on, every GET under `/api/v1/` is answered by this API: by an endpoint above, or with `404`. The routes are
registered before the config-server routes, so a config-server application named `api` with profile `v1` is unreachable.
