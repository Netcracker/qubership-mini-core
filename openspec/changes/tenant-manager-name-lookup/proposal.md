# Proposal

## Why

The read API change served three tenant reads. identity-provider (IDP) also calls
`GET /api/v4/tenant-manager/registration/tenants/{id}/name` through the internal gateway, from
`TenantCacheHolder.getTenantNameFromTenantManager`, to map a realm to a tenant name at startup and on a cache miss.

Without the endpoint IDP cannot read a realm's tenant name: `PrepareTenantsCache` logs the failure at startup, the cache
answers `null`, and the realm-to-tenant mapping is empty for every consumer of IDP. The other three reads are unaffected.

## What Changes

- Serve `GET /api/v4/tenant-manager/registration/tenants/{id}/name` from the tenant snapshot: `200` with the bare `name`,
  `404` with tenant-manager's message when no tenant has that `externalId` or when `id` is not a UUID.
- Correct the consumer analysis: identity-provider reads this path through the internal gateway.
- Leave `/domainName` and `/namespace` out: same shape, still no consumer.

## Capabilities

### New Capabilities

- none.

### Modified Capabilities

- `tenant-manager-read-api`: adds the tenant-name read to the read-only API - its path, matching rule, media type, status
  codes, and the identity-provider consumer that needs it.

## Impact

- `core-legacy-api/core-legacy-api-service`: one handler in `tenant/controller.go`, one route in `lib/runner.go`, tests.
- `core-legacy-api/docs/07-tenant-manager-read-api.md`: the endpoint, its contract and its consumer.
- No chart change: `/api/v4/tenant-manager/registration` is already routed on the internal, private and public gateways,
  and the path needs no new Service or port.
