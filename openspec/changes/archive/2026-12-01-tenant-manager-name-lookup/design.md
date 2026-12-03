# Design

## Context

See `proposal.md` - Why. The read API change (`../tenant-manager-get-api`) left a `tenant` package with a snapshot, its
loader and watcher, and three handlers: list, by-id and `?dns=`. `Controller` reaches the snapshot through
`SnapshotSource`, and `lib/runner.go` registers the routes.

tenant-manager answers this path in `TenantManagerPublicController.getTenantNameById`: `@GET` on `/tenants/{id}/name`, a
lookup by `externalId`, the tenant name as the body, and `404` with `There is no tenant with such id` otherwise. The
class-level `@Produces(APPLICATION_JSON)` sets the media type while JAX-RS's `String` writer writes the body, so the name
travels as a raw string under a JSON content type - tenant-manager's integration test asserts the body equals the name,
with no quotes.

## Goals / Non-Goals

**Goals:**

- Answer IDP's call as tenant-manager does: path, status codes, body and media type.
- Reuse the snapshot and its canonical UUID comparison; no new storage, configuration or chart resource.

**Non-Goals:**

- `/domainName` and `/namespace`: the same handler with another field, but no consumer.
- The `dns` fallback: tenant-manager answers its legacy `dns` column when `name` is empty, while the loader drops an entry
  without a name, so there is nothing here to fall back to.
- Authentication, gateway routes, and the tenants file.

## Decisions

### D1. A handler on the existing controller

`GetTenantNameByExternalID` reads `SnapshotSource.Snapshot()` and calls `ByExternalID`, which compares UUIDs in canonical
form, so an upper-case `id` matches just as it does on the by-id route. Rejected: a second store or an index of names -
the snapshot already answers this lookup.

### D2. tenant-manager's media type, not the `?dns=` one

`200` and `404` both answer `Content-Type: application/json;charset=UTF-8` with a raw string body, as tenant-manager does.
`text/plain` would suit a bare string better and is what our `?dns=` route uses, but a consumer that checks the media type
would then see a difference from the service being replaced. The body is therefore not valid JSON, exactly as in
tenant-manager.

### D3. A malformed id is a `404`, not a `400`

The by-id route validates its `objectId` in the handler and answers `400` with an `errorMessage`. This path has no such
check: tenant-manager rejects a value that is not a UUID during JAX-RS path-parameter conversion, which is a not-found,
and its handler only ever sees a convertible id. The mock therefore answers the not-found contract for a malformed id too,
and the by-id route keeps its `400`. No consumer sends a malformed id.

### D4. No gateway or chart change

`/api/v4/tenant-manager/registration` is already routed on the internal, private and public gateways by
`../tenant-manager-gateway-routes`, and IDP calls through `internal-gateway-service`, the default of
`IdpConfiguration.DEFAULT_APIGATEWAY_URL_HTTP`. The path adds no Service, port or route.

## Risks / Trade-offs

- [The body is a raw string under a JSON media type, which is not valid JSON.] -> Accepted: it is what tenant-manager
  returns, and a client that parsed it as JSON would already fail against tenant-manager.
- [A malformed id answers `404` where the by-id route answers `400`.] -> Accepted: each matches tenant-manager, and the two
  routes differ there for the same reason.
- [The endpoint exposes a tenant name to whoever can reach the gateway] -> Unchanged: the name is already in the list
  response, and the route types and the dummy security middleware stay as they are.
