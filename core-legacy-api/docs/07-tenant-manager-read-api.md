# Tenant Manager read API

`core-legacy-api` serves the read-only tenant-manager endpoints that Cloud Core and BSS services call. The tenants come
from a JSON file mounted from a ConfigMap, not from a tenant-manager database: no tenant is created, activated,
suspended, updated or deleted here.

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/v4/tenant-manager/manage/tenants` | every tenant |
| `GET` | `/api/v4/tenant-manager/manage/tenants/{objectId}` | one tenant, matched by `externalId` |
| `GET` | `/api/v4/tenant-manager/registration/tenants?dns={dns}` | `externalId` by name or domain name |
| `GET` | `/api/v4/tenant-manager/registration/tenants/{id}/name` | tenant name by `externalId`, as a raw string |

Everything else tenant-manager offers is absent: `/watch`, the registration `POST`, the per-field endpoints
(`/domainName`, `/namespace`), `/tenants/{externalId}/namespaces`, `/assets/{tenantUuid}`, and the write endpoints under
`/manage`.

## Tenant fields

Every tenant carries exactly these fields. Every field is always present and never `null`; a value the tenants file
leaves out is served as an empty string.

| Field | Meaning |
| --- | --- |
| `externalId` | Tenant identity, the value the other services call their tenant id. Compared as a UUID. |
| `name` | Tenant name; unique among the tenants, ignoring case. Never empty, because an entry without it is not served. |
| `domainName` | Tenant domain name; shares the uniqueness of `name`. |
| `namespace` | Namespace the tenant runs in. |
| `status` | Always `ACTIVE`. The file cannot express any other status. |

A tenant with an empty `externalId` is listed, but the remaining endpoints cannot reach it: the identifier, DNS and
name lookups have nothing to return.

## List tenants

`GET /api/v4/tenant-manager/manage/tenants` returns every tenant, in file order. `search` and `routes` are accepted and
ignored: every tenant is `ACTIVE`, so `search=status=ACTIVE` selects everything, and no routes are computed here.

```
$ curl -s localhost:8080/api/v4/tenant-manager/manage/tenants
[{"externalId":"38dd47ab-487f-4521-b74f-795fc41d5de0","name":"default","domainName":"","namespace":"","status":"ACTIVE"},
 {"externalId":"1eb04a1e-80da-413a-af2d-628960becca7","name":"probe","domainName":"api-spec-probe","namespace":"junit-in-k8s","status":"ACTIVE"}]
```

With no tenant loaded the body is `[]`.

## Get one tenant

`GET /api/v4/tenant-manager/manage/tenants/{objectId}` matches the path value against `externalId`. The parameter keeps
tenant-manager's name and is parsed as a UUID for the same reason; the tenant data itself has no `objectId`.

```
$ curl -s localhost:8080/api/v4/tenant-manager/manage/tenants/1EB04A1E-80DA-413A-AF2D-628960BECCA7
{"externalId":"1eb04a1e-80da-413a-af2d-628960becca7","name":"probe","domainName":"api-spec-probe","namespace":"junit-in-k8s","status":"ACTIVE"}
```

A value that is not a UUID is a client error, an unknown UUID is not found:

```
$ curl -s localhost:8080/api/v4/tenant-manager/manage/tenants/foobar
{"errorMessage": "ObjectId = foobar is not valid"}

$ curl -s localhost:8080/api/v4/tenant-manager/manage/tenants/11111111-1111-1111-1111-111111111111
Tenant with objectId = 11111111-1111-1111-1111-111111111111 was not found
```

## Find a tenant by DNS name

`GET /api/v4/tenant-manager/registration/tenants?dns={dns}` answers `text/plain` with the bare `externalId`: no quotes,
no newline. The value is compared, ignoring case, against `name` first and `domainName` second; `namespace` is not
matched. The value does not have to be a hostname.

```
$ curl -s 'localhost:8080/api/v4/tenant-manager/registration/tenants?dns=api-spec-probe'
1eb04a1e-80da-413a-af2d-628960becca7
```

No match, an empty or absent `dns`, and a matched tenant without an `externalId` all answer `404` with an empty body.

## Get a tenant name

`GET /api/v4/tenant-manager/registration/tenants/{id}/name` matches `id` against `externalId` and answers with the
tenant's `name` as a raw string: no quotes, no newline, no JSON encoding. The identifier is compared as a UUID, so its
letter case does not matter.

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

## The tenants file

The file is a JSON array. An entry may carry the four fields of the file format; unknown keys are ignored, and a
`status` key has no effect.

```json
[
  {"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
  {"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe", "domainName": "api-spec-probe", "namespace": "junit-in-k8s"}
]
```

An entry is left out, with a warning in the log, when it has no `name`, when its `externalId` repeats a non-empty one
of an earlier entry, or when its `name` or `domainName` equals, ignoring case, the `name` or `domainName` of an earlier
entry. The rest of the file is still served.

The file is optional. Without it, and while it is unreadable or malformed, the service serves the tenants it loaded
last - an empty list at startup - and the readiness probe stays green.

## Reloading

The service watches the directory the file lives in and re-reads it on every change, so editing the ConfigMap is
enough; no restart and no pod roll. A periodic re-read every 30 seconds backs the watch up, because a container's file
system can coalesce or delay notifications. A file that cannot be read or parsed never replaces what is already served.

## Deployment

The chart mounts a ConfigMap named `<SERVICE_NAME>-tenants` read-only at `/etc/tenants`. The ConfigMap is not part of
this chart: the deployment that owns the tenant list creates it, with the tenants under the key `tenants.json` and any
other keys it needs. The volume is `optional: true`, so a deployment that creates no ConfigMap still starts, with an
empty tenant list.

The service reads `/etc/tenants/tenants.json` and re-reads it every 30 seconds as a fallback. Both values are defaults in
`application.yaml`; the environment variables `TENANT_FILE` and `TENANT_RELOAD_INTERVAL` override them, and the chart
sets neither, so changing them means changing the deployment.

### Gateway routes

The chart exposes the API through the `tenant-manager` Service on port 8080, which selects the same pods as
`config-server`. That name is the one direct consumers such as maas-agent resolve, and it is the backend of every route.

The routes mirror tenant-manager's route types:

| Paths | Gateways |
|-------|----------|
| `/api/v4/tenant-manager` (also `/watch`) | `internal-gateway-service` |
| `/api/v4/tenant-manager/manage`, `/api/v4/tenant-manager/registration` | `private-gateway-service` |
| `/api/v4/tenant-manager/registration` | `public-gateway-service` |

`SERVICE_MESH_TYPE` selects the representation: `Core` (the default) renders `core.netcracker.com/v1` `Mesh` resources
with `subKind: RouteConfiguration`; `Istio` renders `gateway.networking.k8s.io/v1` `HTTPRoute` resources. The public
registration route is what domain-resolver-frontend calls for `?dns=`.

The `tenant-manager` Service takes the name the old release used, so the old tenant-manager release must be removed before
this chart is installed.

