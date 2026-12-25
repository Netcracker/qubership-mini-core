# Spec Delta

## ADDED Requirements

### Requirement: Resolve a tenant name by externalId

The service SHALL answer `GET /api/v4/tenant-manager/registration/tenants/{id}/name` with the `name` of the tenant whose
`externalId` equals `id`, compared as a UUID so that letter case does not matter. A `200` SHALL carry
`Content-Type: application/json;charset=UTF-8` and the `name` itself as the body: no quotes, no newline, no JSON encoding.
No other tenant field SHALL be served by this path.

#### Scenario: Tenant found

- **WHEN** a client requests the path with an `id` that equals a loaded tenant's `externalId`
- **THEN** the answer is `200`, `application/json;charset=UTF-8`, with the tenant's `name` as the raw body

#### Scenario: Identifier in another letter case

- **WHEN** `id` equals a loaded tenant's `externalId` but with upper-case hex digits
- **THEN** the answer is `200` with the same `name` as for the lower-case form

#### Scenario: Name is not JSON-encoded

- **WHEN** the matched tenant's `name` is `default`
- **THEN** the body is `default`, not `"default"`, and carries no trailing newline

### Requirement: Answers for a name that cannot be resolved

The service SHALL answer `404` with `Content-Type: application/json;charset=UTF-8` and the body
`There is no tenant with such id` when no tenant has the requested `externalId`, when `id` is not a UUID, and when the
snapshot is empty. The endpoint SHALL exist without a tenants file.

#### Scenario: Unknown identifier

- **WHEN** `id` is a UUID that matches no loaded tenant's `externalId`
- **THEN** the answer is `404` with the body `There is no tenant with such id`

#### Scenario: Malformed identifier

- **WHEN** `id` is not a UUID
- **THEN** the answer is `404` with the body `There is no tenant with such id`

#### Scenario: Tenant without externalId

- **WHEN** the loaded tenant has no `externalId`
- **THEN** every `id` answers `404` with the body `There is no tenant with such id`

#### Scenario: Empty snapshot

- **WHEN** no tenants file was loaded
- **THEN** the answer is `404` with the body `There is no tenant with such id`

### Requirement: identity-provider reads the tenant name

identity-provider SHALL be able to resolve a realm's tenant name through this path on the internal gateway, and the read
API SHALL treat it as a consumer: the path is served, routed and documented, and a change to it needs identity-provider's
call site in `TenantCacheHolder.getTenantNameFromTenantManager` checked.

#### Scenario: IDP startup

- **WHEN** identity-provider runs `PrepareTenantsCache` and requests the name of a realm that is an active tenant's
  `externalId`
- **THEN** it receives `200` with that tenant's `name` and caches it under the realm id

#### Scenario: IDP and a realm that is not a tenant

- **WHEN** identity-provider requests the name of a realm that matches no loaded tenant
- **THEN** it receives `404`, logs the error and keeps no cache entry for that realm
