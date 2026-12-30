# Tenant Manager read API

`core-legacy-api` serves the read-only tenant-manager endpoints that Cloud Core, Cloud-Admin and BSS services call. The
tenants come from a JSON file mounted from a ConfigMap, not from a tenant-manager database: no tenant is created,
activated, suspended, updated or deleted here.

The tenant responses also carry the route data that site-management used to supply: each tenant's services and trusted
hosts. There is no separate site-management API and no `site-management` Service. The tenant-manager REST paths and
response fields stay the same; this service only reads the route configuration itself instead of forwarding to
site-management.

The API exists only with `DECLARATIVE_TENANT_ENABLED=true`, off by default: that flag marks an environment where tenants
are declared by the deployment and the `tenant-manager` service is not installed. With the flag off this service serves
none of these paths and publishes no `tenant-manager` Service or route; see [Declarative tenant mode](#declarative-tenant-mode).

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/v4/tenant-manager/manage/tenants` | every tenant, with services and optionally routes |
| `GET` | `/api/v4/tenant-manager/manage/tenants/{objectId}` | one tenant, matched by `externalId`, with services and routes |
| `GET` | `/api/v4/tenant-manager/registration/tenants?dns={dns}` | `externalId` by tenant name |
| `GET` | `/api/v4/tenant-manager/registration/tenants/{id}/name` | tenant name by `externalId`, as a raw string |

Everything else tenant-manager offers is absent: the registration `POST`, the `/domainName` and `/namespace` per-field
endpoints, `/tenants/{externalId}/namespaces`, `/assets/{tenantUuid}`, and the write endpoints under `/manage`. There are
no `/api/v1` or `/api/v1/site-management` reads; those paths answer `404`.

## Tenant fields

Every tenant carries these fields. Every field is always present and never `null`; a value the tenants file leaves out is
served as an empty string, and an empty list is `[]`.

| Field | Meaning |
| --- | --- |
| `externalId` | Tenant identity, served from the tenants file's `tenantId` field. The value the other services call their tenant id. Compared ignoring case. |
| `name` | Tenant name. Served as the file writes it, including empty. |
| `namespace` | Namespace the tenant runs in. |
| `status` | Always `ACTIVE`. The file cannot express any other status. |
| `services` | The tenant's services and the general ones, as `{id, name, url}`. |
| `routes` | The tenant's trusted hosts: its own hosts, the general hosts and the common external hosts. The list read fills it only for `routes=true`; the single-tenant read always fills it. |

Entries are served exactly as the file lists them: nothing is checked, filtered or reordered. A value repeated across
entries is not rejected; a lookup answers with the first entry carrying it.

A tenant with an empty `externalId` is listed, but the remaining endpoints cannot reach it: the identifier, DNS and
name lookups have nothing to return.

## List tenants

`GET /api/v4/tenant-manager/manage/tenants` returns every tenant, in file order. `search` is accepted and ignored:
every tenant is `ACTIVE`, so `search=status=ACTIVE` selects everything. `routes=true` fills each tenant's `routes` list;
without it the list is empty. The scheme of the `services` URLs is the first `X-Forwarded-Proto` value, else
`CLOUD_PROTOCOL`.

```
$ curl -s 'localhost:8080/api/v4/tenant-manager/manage/tenants?routes=true'
[{"externalId":"38dd47ab-487f-4521-b74f-795fc41d5de0","name":"default","namespace":"","status":"ACTIVE",
  "services":[{"id":"public-gateway-service","name":"Public Gateway","url":"https://pgw.example.com/"}],
  "routes":["pgw.example.com","common.example.com"]},
 {"externalId":"1eb04a1e-80da-413a-af2d-628960becca7","name":"probe","namespace":"junit-in-k8s","status":"ACTIVE",
  "services":[],"routes":[]}]
```

With no tenant loaded the body is `[]`. A malformed tenants file makes this read answer `500 {"error": ...}`, because
the services and routes are part of the tenant response.

## Get one tenant

`GET /api/v4/tenant-manager/manage/tenants/{objectId}` matches the path value against `externalId`, ignoring case. The
parameter keeps tenant-manager's name and is parsed as a UUID for the same reason; the tenant data itself has no
`objectId`.

```
$ curl -s localhost:8080/api/v4/tenant-manager/manage/tenants/1EB04A1E-80DA-413A-AF2D-628960BECCA7
{"externalId":"1eb04a1e-80da-413a-af2d-628960becca7","name":"probe","namespace":"junit-in-k8s","status":"ACTIVE",
 "services":[{"id":"public-gateway-service","name":"Probe Gateway","url":"https://probe-pgw.example.com/"}],
 "routes":["probe-pgw.example.com","pgw.example.com","common.example.com"]}
```

A value that is not a UUID is a client error, an unknown UUID is not found:

```
$ curl -s localhost:8080/api/v4/tenant-manager/manage/tenants/foobar
{"errorMessage": "ObjectId = foobar is not valid"}

$ curl -s localhost:8080/api/v4/tenant-manager/manage/tenants/11111111-1111-1111-1111-111111111111
Tenant with objectId = 11111111-1111-1111-1111-111111111111 was not found
```

The scheme of the `services` URLs is the first `X-Forwarded-Proto` value, else `CLOUD_PROTOCOL`.

## Route data

The routes are declared beside the tenants in the same optional `tenants.json` file. They are read on every request,
so a changed ConfigMap is served as soon as the kubelet publishes it.

| Property | Environment variable | Default | Meaning |
| --- | --- | --- | --- |
| `declarative.tenant.file` | `DECLARATIVE_TENANT_FILE` | `/etc/tenants/tenants.json` | Path of the tenants and routes file |
| `tenant.common.file` | `TENANT_COMMON_FILE` | `/etc/tenant-manager-configs/common-external-routes.json` | Path of the common hosts; `SITE_COMMON_FILE` remains accepted |
| `cloud.protocol` | `CLOUD_PROTOCOL` | `https` | Scheme of generated URLs |

`tenants.json` is a JSON object with a `tenants` array and an optional top-level `routes` array. Top-level routes are
common and visible to every tenant. A tenant may carry its own `routes` array; those routes belong to that tenant
directly and do not need a `tenant` field. Each tenant entry identifies the tenant with `tenantId`; the API serves
that value as `externalId` for compatibility with tenant-manager. Each route may carry `id`, `name`, `host` and
`path`; `id` and `host` are required and `name` defaults to `id`.

```json
{
  "tenants": [
    {
      "tenantId": "1eb04a1e-80da-413a-af2d-628960becca7",
      "name": "probe",
      "routes": [
        {"id": "domain-resolver-frontend", "host": "drf.example.com", "path": "/ui"}
      ]
    }
  ],
  "routes": [
    {"id": "public-gateway-service", "name": "Public Gateway", "host": "public-gateway.example.com"}
  ]
}
```

A bare tenants array is still accepted: it may carry nested tenant routes but has no common routes. A top-level route
may still carry the legacy `tenant` field; nested routes always belong to the tenant that contains them. A tenant sees
its own routes and the common ones; when both have the same `id` the tenant's route wins. The common external hosts are
a JSON array of hosts in `common-external-routes.json`, trusted by every tenant. Routes without `id` or `host` are
skipped with a warning, and a file that cannot be parsed makes the tenant reads answer `500 {"error": ...}`.

Service entries are `{id, name, url}`. The service `id` is part of the answer: Cloud-Admin's Control Panel matches it
against `service-portal` and `shopping-portal` to render portal links. URLs are `scheme://host/path/`; a route without a
path is `scheme://host/`.

The tenants file and the common-hosts file are optional: without them every services and routes list is empty. A changed
ConfigMap is served as soon as the kubelet publishes it.

## Find a tenant by DNS name

`GET /api/v4/tenant-manager/registration/tenants?dns={dns}` answers `text/plain` with the bare `externalId`: no quotes,
no newline. The value is compared, ignoring case, against `name`; `namespace` is not matched. The value does not have
to be a hostname.

```
$ curl -s 'localhost:8080/api/v4/tenant-manager/registration/tenants?dns=probe'
1eb04a1e-80da-413a-af2d-628960becca7
```

No match, an empty or absent `dns`, and a matched tenant without an `externalId` all answer `404` with an empty body.

## Get a tenant name

`GET /api/v4/tenant-manager/registration/tenants/{id}/name` matches `id` against `externalId`, ignoring case, and
answers with the tenant's `name` as a raw string: no quotes, no newline, no JSON encoding.

```
$ curl -s localhost:8080/api/v4/tenant-manager/registration/tenants/38dd47ab-487f-4521-b74f-795fc41d5de0/name
default
```

identity-provider is the consumer: it builds the realm-to-tenant-name cache at startup and resolves a realm again on a
cache miss, with this path through the internal gateway.

The answer carries tenant-manager's own content type, `application/json;charset=UTF-8`, although the body is not valid
JSON: it is the bare string tenant-manager returns, and clients read it as text.

An `id` that matches no tenant, and one that is not a UUID at all, answer `404` with tenant-manager's message:

```
$ curl -s localhost:8080/api/v4/tenant-manager/registration/tenants/11111111-1111-1111-1111-111111111111/name
There is no tenant with such id
```

## Change stream

`GET /api/v4/tenant-manager/watch` is a WebSocket carrying SockJS frames around STOMP, which is what the consumers'
clients speak. Any path below it is accepted, because the clients append `<server>/<session>/websocket` to the URL they
are configured with. A request without the upgrade headers answers `400`.

The one exception is `GET /api/v4/tenant-manager/watch/info`, the SockJS info request: it answers `200` with
`{"websocket":true}`, as tenant-manager does. Clients that build the WebSocket URL themselves, such as the Go and MaaS
clients, never send it; a full SockJS client such as Spring's `SockJsClient` sends it first and gives up on the connection
when it fails.

An upgrade that carries an `Origin` header is accepted whatever the header names, as tenant-manager accepts it: a
WebSocket handshake is not subject to CORS, and tenant-manager never checks the header.

The exchange is the one tenant-manager serves:

| Direction | Frame |
| --- | --- |
| server, on upgrade | `o` |
| client | `CONNECT` |
| server | `CONNECTED` |
| client | `SUBSCRIBE` to `/channels/tenants` |
| server | `MESSAGE` with `{"type":"SUBSCRIBED","tenants":[…]}` |
| server, on a tenants file change | `MESSAGE` with `{"type":"MODIFIED","tenants":[tenant]}` |
| client | `DISCONNECT` with a `receipt` header |
| server | `RECEIPT` with `receipt-id` |
| server, while idle | `h` every 25 seconds |

Three behaviours a consumer should know:

- A tenant that appears is announced as `MODIFIED`, never as `CREATED`: the MaaS client drops `CREATED`, so its tenant
  list would never gain the tenant. site-management upserts on every event that is not `DELETED`, and control-plane
  ignores the event type altogether.
- Nothing is announced when a tenant leaves the file, and a reload that changes nothing sends nothing. A consumer that
  has to be sure takes the next `SUBSCRIBED` snapshot, which a reconnect always delivers.
- A subscriber that falls behind by more than 64 events is disconnected rather than slowing the reload for everyone; its
  client reconnects and receives a fresh snapshot.

## The tenants file

The file is the canonical JSON object with a `tenants` array and an optional top-level `routes` array for common routes.
Each tenant entry may carry its own `routes` array for routes tied directly to that tenant. A tenant entry may carry the
three metadata fields of the file format (`tenantId`, `name` and `namespace`); the API serves `tenantId` as `externalId`.
The object must carry the `tenants` key; the older bare tenants array remains accepted for migration, with nested tenant
routes only and no common routes. Unknown keys are ignored except the removed `domainName` key, which is rejected as
deprecated, and a `status` key has no effect. The routes are described under
[Route data](#route-data).

The file is optional. When it is absent at startup, the service starts with an empty tenant list and the readiness
probe stays green. When the file exists but cannot be read or parsed at startup, the service fails to start rather than
serve a tenant list the file contradicts. After startup, a file that cannot be parsed never replaces the last
successfully loaded snapshot used by registration lookups and `/watch`; an error is logged. List and single-tenant
reads parse the routes from the same file on every request and answer `500` while it cannot be parsed. A file that
disappears is served as an empty list.

## Reloading

The service watches the directory the tenants file lives in and re-reads it on every change, so editing the ConfigMap is
enough; no restart and no pod roll. A tenants file that disappears is served as an empty list. A tenants file that
cannot be parsed never replaces the snapshot used by registration lookups and `/watch`; an error is logged, while list
and single-tenant reads answer `500` because they parse routes from the file on every request. The routes are read from
the same file on each request and need no separate watcher.

## Deployment

The chart mounts two optional ConfigMaps read-only:

| ConfigMap | Mount path | Key | Read by |
| --- | --- | --- | --- |
| `tenants` | `/etc/tenants` | `tenants.json` | the tenant snapshot and the route reader |
| `tenant-manager-configs` | `/etc/tenant-manager-configs` | `common-external-routes.json` | the route reader |

The chart renders neither ConfigMap. The service reads the tenants file named by `declarative.tenant.file`
(`/etc/tenants/tenants.json` in `application.yaml`) and the common hosts named by `tenant.common.file`
(`/etc/tenant-manager-configs/common-external-routes.json`); the old `site.common.file` key remains accepted when
`tenant.common.file` is unset.

### Configuration files and ownership

Both ConfigMaps are supplied by the deployment; the chart only mounts them. A deployment may let an external
tenant-provisioning component create, update and repair them, or manage them manually. The service never writes them
and does not check who produced them.

The deployment owns the content and format of `tenants.json` and `tenant-manager-configs`. This service is the reader:
it accepts the canonical `{"tenants": [...], "routes": [...]}` object documented here, also accepts the older bare
tenants array for migration compatibility, and ignores unknown keys except the rejected `domainName` key. From
`tenant-manager-configs` it reads only `common-external-routes.json`.

Declarative tenant mode does not require an external provisioning component at runtime. The ConfigMaps can be created
and updated manually (for example by GitOps or by an integration-test fixture), and the service does not keep them in
sync. Both volumes are optional; without them the API starts and serves an empty tenant list with empty `services` and
`routes` lists, which is a valid response. Without a provisioning component, the deployment process must update the
ConfigMaps when tenants or routes change.

### Declarative tenant mode

`DECLARATIVE_TENANT_ENABLED` (chart value and environment variable, default `false`) decides whether this service is the
tenant-manager API at all.

It is `true` only on an environment deployed in declarative tenant mode, where tenants are declared by the deployment
and the `tenant-manager` microservice is not installed. There this service serves the read API and `/watch`, and its
chart publishes the `tenant-manager` Service and the routes below.

With the flag `false` the legacy `tenant-manager` service is the one deployed, so it owns the `/api/v4/tenant-manager`
paths and the `tenant-manager` Service name. This service then registers no tenant endpoint and starts no watcher - every
tenant path answers `404` - and the chart renders no `tenant-manager` Service, no satellite stub and no route resource.
The tenant code stays in the binary and is switched on only by the flag.

The chart guards and the process read the same value, the process through `configloader` as
`declarative.tenant.enabled`, so they cannot disagree about which mode the deployment is in.

### Gateway routes

In declarative tenant mode the chart exposes the API through the `tenant-manager` Service on port 8080, which selects the
same pods as `config-server`. That name is the one direct consumers such as maas-agent resolve, and it is also the name
the clients' `Context` and the gateway backends use.

The routes follow tenant-manager's route types, and their mechanism follows the mesh:

| Paths | Route type | Gateways |
|-------|------------|----------|
| `/api/v4/tenant-manager` (also `/watch`) | `INTERNAL` | `internal-gateway-service` |
| `/api/v4/tenant-manager/manage` | `PRIVATE` | `private-gateway-service`, `internal-gateway-service` |
| `/api/v4/tenant-manager/registration` | `PUBLIC` | `public-gateway-service`, `private-gateway-service`, `internal-gateway-service` |

In `Core` (the default) the chart declares the routes as `Mesh` resources with `subKind: RouteConfiguration`, one per
gateway; core-operator reconciles them into Control Plane, the declarative form the platform's charts use. In `Istio`
the chart renders `HTTPRoute` resources shaped like tenant-manager's own. Nothing is registered from the process, so
the two mechanisms never write the same routes twice. `SERVICE_MESH_TYPE` selects the mode.

Both route sets point at the `tenant-manager` Service on port 8080.

The name `tenant-manager` is fixed on purpose. It is the alias that direct consumers and the gateway backends call, and
the name the old tenant-manager release used; the deployment pipeline's `DEPLOYMENT_RESOURCE_NAME` for this release is
`core-legacy-api-v1`, so the alias cannot follow it. `DEPLOYMENT_VERSION` - set by the pipeline, `v1` in Cloud Core - goes
into the `version` of the Core route configuration, the field Control Plane uses to tie routes to a deployment. Empty,
the default here, is what the runtime registrar sent, because the Deployment does not export `deployment.version`.

The public registration route is what domain-resolver-frontend calls for `?dns=`; identity-provider reaches the
registration route and the manage route through the internal gateway.

### Baseline and satellite

A composite satellite does not run its own tenant-manager: the name resolves to the baseline. The chart mirrors that.

When `BASELINE_ORIGIN` is empty - a baseline - the chart renders the `tenant-manager` Service and publishes the routes
of the selected mesh type. With `DECLARATIVE_TENANT_ENABLED=false` it renders and publishes nothing, as described above.

When `BASELINE_ORIGIN` is set - a satellite - the chart renders no route resource and only an `ExternalName` Service
`tenant-manager`, created as a `pre-install,pre-upgrade` Helm hook, that resolves to
`tenant-manager.<BASELINE_CONTROLLER|BASELINE_ORIGIN>.svc.cluster.local`. The tenant API belongs to the baseline, so
neither mesh type publishes routes here. The Deployment still runs, since the same pods serve the Config Server API, so in
declarative tenant mode the tenant handlers answer on the pod address but not by the `tenant-manager` name.

The `tenants` and `tenant-manager-configs` ConfigMaps belong to the baseline deployment and are supplied there, as
described under [Configuration files and ownership](#configuration-files-and-ownership). Satellites do not receive
copies and use only the `tenant-manager` ExternalName service to reach the baseline API.

In declarative tenant mode the `tenant-manager` Service takes the name the old release used, so the old tenant-manager
release must be removed before the flag is turned on.
