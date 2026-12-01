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
| Routes: which service is published on which host, for which tenant | `routes.json`, in the same ConfigMap |

Tenants are identified by `externalId`. The tenant-manager `objectId` does not exist.

`routes.json` is read on every request, so a change to the ConfigMap is served as soon as the kubelet publishes it. The
file is optional: without it every list is empty. A file that cannot be parsed makes the endpoints that need it answer
`500 {"error": ...}`. Routes without `id` or `host` are skipped with a warning.

```json
{
  "routes": [
    {"id": "public-gateway-service", "name": "Public Gateway",
     "host": "public-gateway.example.com"},
    {"id": "domain-resolver-frontend", "host": "drf.example.com", "path": "/ui",
     "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"}
  ],
  "commonHosts": ["login.other-environment.example.com"]
}
```

| Field | Meaning |
| --- | --- |
| `id` | Service id. Required. |
| `name` | Name shown in the services list. Defaults to `id`. |
| `host` | Host of the route. Required. |
| `path` | Path of the route. Defaults to none. |
| `tenant` | `externalId` of the owning tenant. Without it the route is general and every tenant sees it. |
| `commonHosts` | Hosts trusted for every tenant that belong to no service, such as the login page of another environment. |

A tenant sees its own routes and the general ones. When both have the same `id` the tenant's route wins.

## Endpoints

Paths are relative to `/api/v1`. Through a gateway they carry the prefix `/api/v1/site-management`, which the gateway
route rewrites to `/api/v1`; a caller that uses the `site-management` Service directly, such as a composite satellite
asking for the identity-provider route, sends `/api/v1/...` itself.

| Endpoint | Answer |
| --- | --- |
| `GET /trusted-hosts` | `{"cloud-common": [hosts]}`: the general hosts and `commonHosts`. Per-tenant hosts are at `trusted-hosts/{tenantId}`. |
| `GET /trusted-hosts/{tenantId}` | `{"routes": [hosts]}`: the tenant's hosts, then the general ones. An unknown tenant answers `500`. |
| `GET /annotated-routes?tenantId=` | `[{"name", "url"}]` for the tenant. `async` is the URL scheme, not `protocol`. `ignoreMissing=true` gives an unknown tenant the general services. No `tenantId` answers `400`, an unknown tenant `404`. |
| `GET /identity-provider-route?tenantId=` | One entry, `identity-provider`, whose URL is the URL of `public-gateway-service`. Same parameters and errors as `annotated-routes`. |
| `GET /tenants/current/services` | Services for the tenant in the `Tenant` header, or the general ones without it. The scheme is the first `X-Forwarded-Proto` value. An unknown tenant answers `500` with a plain text body. |
| `GET /routes` | The route scheme of every tenant that has an `externalId`. |
| `GET /routes/{tenantId}` | The tenant's scheme: `tenantId` and `sites.default.<service id>: [host]`. `mergeGeneral=false` leaves the general routes out, here and in `GET /routes`. An unknown tenant answers `404`. |
| `GET /routes/{tenantId}/site` | `default` as plain text when the tenant has the host in the `url` header (a host, with or without scheme and path), `404` otherwise. `400` without the header, `500` for an unknown tenant. |
| `GET /search?host=` | The schemes of the tenants that have the host among their own routes, ignoring case. `host` may carry a scheme and a path. `400` without a host or with one that cannot be parsed. |
| `GET /tenants/current/service/name` | The service name of the tenant in the `Tenant` header, as a JSON string: `tenant-` and the tenant's name in lower case, at most 63 characters, as site-management generated it. `400` without the header, `500` for an unknown tenant. Also served as `/api/v4/tenant-manager/manage/tenants/current/service/name`. |
| `GET /openshift-routes` | Every route in the shape of a cluster route, with the tenant annotation (`GENERAL` for a general route), the name, the host and the path, and no `tls` block. |
| `GET /public-services` | Always `[]`. |

Error bodies are `{"error": "..."}`. URLs are `scheme://host/path/`; a route without a path is `scheme://host/`. The
default scheme is `CLOUD_PROTOCOL`, `https` when it is not set.

## What is not provided

Compared with site-management 2.13.1:

- Everything that writes: tenant registration, route create, update and delete, activate and deactivate, validation,
  cache reset and the redirect-URI sync to identity-provider. Under deploy-time tenants the operators own these.
- `annotated-routes-bulk`: its only caller was the tenant-manager microservice. Any other GET under `/api/v1` answers
  `404` with `{"error": "This site-management endpoint is not provided"}`; without that, config-server's
  `/:application/:profile/:label` would answer `GET /api/v1/validate` with `200` and an empty environment.
- Several sites per tenant. There is one, `default`; the `site` parameter is ignored.
- Cluster discovery. `openshift-routes` lists the routes file, and its `namespace`, `name` and `namespaces` parameters
  are ignored. `public-services` has no cluster to read and is empty.
- Forwarding `identity-provider-route` to a baseline in a composite satellite.
- Fields that no caller reads are not returned: the `id` and `description` of a service, the `tenants` list and the `tenant`
  key of per-tenant trusted hosts, the tenant name, domain name, namespaces, `active`, `tenantAdmin` and `serviceName` of a
  route scheme, and the service-id annotation and `spec.to` of a cluster route. Cluster routes keep `metadata.name`, because
  the cluster-route shape requires it. The round-trip fields of a route scheme come back only if the write endpoints that
  tenant-manager posted them to are added (Q-WRITE).
- The `null` that site-management answered for an empty services list. Empty lists are `[]`.

## Access

There is no authorization. Every endpoint, here and in the tenant-manager read API, answers any caller: `permitAll`.
Site-management enforced `policies.conf` with an internal Keycloak middleware (an M2M or admin token for
`annotated-routes`, `identity-provider-route`, `public-services` and `openshift-routes`, named services for some writes),
and `core-legacy-api` runs with the open-source dummy security middleware, so it cannot. The answers are hosts, service
names and tenant ids that `trusted-hosts` and `routes` already gave to anyone, and nothing can be changed through the API.
That holds only while the API stays read-only: an endpoint that changes something needs authorization first.

## Enabling

`DECLARATIVE_TENANT_ENABLED` turns on this API and the tenant-manager read API together. It is a Helm value, passed to
the service as the environment variable of the same name.

| | `false` (default) | `true` |
| --- | --- | --- |
| Service | Neither API is registered and the tenants file is not read. | Both APIs are registered and the tenants file is watched. |
| Services | Only `config-server`. | `site-management` and `tenant-manager` as well, both on port 8080, selecting the `core-legacy-api` pods. |
| Gateway routes (Istio) | None. | See below. |
| Microservices | Installed from their own charts. | Not installed; the chart of each is left out of the deployment. |

The two Services keep the names callers already use: gateway routes, other services, and composite satellites, which
call `site-management.<baseline namespace>:8080`. With the flag off the Services are not rendered, so they do not clash
with the ones the microservice charts create.

With `SERVICE_MESH_TYPE` set to `Istio`, the chart renders `HTTPRoute` resources, the same ones the two microservice
charts declared:

| Route | Prefix | Gateways | Backend |
| --- | --- | --- | --- |
| `<SERVICE_NAME>-site-management-routes` | `/api/v1/site-management`, rewritten to `/api/v1/` | public, private, internal | `site-management` |
| the same resource | `/api/v4/tenant-manager/manage/tenants/current/service/name`, rewritten to `/api/v1/tenants/current/service/name` | public, private, internal | `site-management` |
| `<SERVICE_NAME>-tenant-manager-private` | `/api/v4/tenant-manager/manage` | private, internal | `tenant-manager` |
| `<SERVICE_NAME>-tenant-manager-public` | `/api/v4/tenant-manager/registration` | public, private, internal | `tenant-manager` |

The two tenant-manager routes are left out when `BASELINE_ORIGIN` is set, as in the tenant-manager chart: a composite
platform has one tenant-manager, in the baseline. The gateway names come from `ISTIO_PUBLIC_GATEWAY_NAME`,
`ISTIO_PRIVATE_GATEWAY_NAME` and `INTERNAL_SERVICE_NAME`.

With the `Core` mesh the chart renders no routes. There the control-plane holds the routes, and the service does not
register them, so a deployment on the `Core` mesh has to register `/api/v1/site-management` and the two tenant-manager
prefixes itself.

## Configuration

| Property | Environment variable | Default | Meaning |
| --- | --- | --- | --- |
| `declarative.tenant.enabled` | `DECLARATIVE_TENANT_ENABLED` | `false` | Registers this API and the tenant-manager read API |
| `site.routes.file` | `SITE_ROUTES_FILE` | `/etc/tenants/routes.json` | Path of the routes file |
| `cloud.protocol` | `CLOUD_PROTOCOL` | `https` | Scheme of the URLs when a request does not name one |

The chart already mounts the `<SERVICE_NAME>-tenants` ConfigMap at `/etc/tenants`, so `routes.json` is a second key of
that ConfigMap and needs no mount change.

With the flag on, every GET under `/api/v1/` is answered by this API: by an endpoint above, or with `404`. The routes are
registered before the config-server routes, so a config-server application named `api` with profile `v1` is unreachable.
