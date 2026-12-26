# tenant-manager-read-api Specification

## Purpose

Answers the read-only tenant-manager lookups that Cloud Core and BSS consumers perform, from a tenant list supplied as
mounted configuration instead of a tenant-manager database.

## Requirements

### Requirement: domainName is deprecated and rejected

The removed `domainName` field SHALL NOT be accepted. A tenants file entry that contains a `domainName` key, even with an
empty value, SHALL be treated as malformed with the error `domainName is deprecated and no longer supported`, so it never
replaces the served tenant snapshot and route reads answer `500`.

#### Scenario: Tenants file carries domainName

- **WHEN** a loaded tenants file contains a tenant entry with `domainName`
- **THEN** the file is rejected with `domainName is deprecated and no longer supported`
- **AND** the route reads answer `500` instead of serving the entry without the field

### Requirement: Tenant snapshot from an optional mounted file

On start the service SHALL load the tenant snapshot from the JSON file at the configured path, `/etc/tenants/tenants.json`
by default. The file is optional: when it is absent, the service SHALL start with an empty snapshot and log a warning.
When the file exists but cannot be read or parsed, startup SHALL fail rather than serve a tenant list the file
contradicts. After startup, a file that cannot be parsed SHALL NOT replace the last successfully loaded snapshot; a
warning is logged while the previous snapshot keeps being served.

#### Scenario: Tenants file present

- **WHEN** the service starts and the file holds a JSON array of tenants
- **THEN** those tenants are served by the tenant endpoints

#### Scenario: Tenants file absent

- **WHEN** the service starts and the file does not exist
- **THEN** the service starts normally with an empty snapshot and logs a warning

#### Scenario: Tenants file malformed at start

- **WHEN** the file exists but cannot be read or does not contain valid tenant JSON
- **THEN** startup fails with an error and the service does not serve an empty or partial tenant list

#### Scenario: Tenants file malformed on reload

- **WHEN** the file is replaced with content that cannot be parsed
- **THEN** the last successfully loaded snapshot is kept and a warning is logged

### Requirement: Entries are served as written

Every entry of the tenants file SHALL be served, in file order, with no validation, filtering or reordering: an entry
without a `name`, without an `externalId`, or repeating a value of another entry SHALL still be served. A lookup SHALL
answer with the first entry that carries the requested value.

#### Scenario: Entry without name

- **WHEN** an entry has no `name` or an empty one
- **THEN** that entry is served with an empty `name`

#### Scenario: Entry without externalId

- **WHEN** an entry has no `externalId` or an empty one
- **THEN** that entry is served with an empty `externalId`

#### Scenario: Duplicate externalId

- **WHEN** two entries carry the same non-empty `externalId`
- **THEN** both are served and the by-id lookup answers with the first of them

### Requirement: Snapshot follows file changes without restart

The service SHALL re-read the tenants file when the directory it lives in reports a change, and SHALL replace the served
snapshot atomically so that concurrent requests see either the old or the new snapshot.

#### Scenario: Tenant added to the file

- **WHEN** an entry is added to the mounted file
- **THEN** a subsequent list request includes it without restarting the service

#### Scenario: Tenant removed from the file

- **WHEN** an entry is removed from the mounted file
- **THEN** a subsequent list request no longer includes it

#### Scenario: Failure during reload

- **WHEN** a change makes the file unreadable or malformed
- **THEN** the tenant snapshot keeps the last successfully loaded snapshot, registration lookups keep answering from
  it, and list/detail reads that read route data directly from the file answer `500`

### Requirement: List all tenants

`GET /api/v4/tenant-manager/manage/tenants` SHALL answer `200` with a JSON array holding every tenant of the snapshot, and
`[]` when the snapshot is empty. Every element SHALL carry the tenant representation: `services` is filled for every
tenant, and `routes` is filled only when `routes=true` (otherwise `routes` is `[]`). The `search` query parameter SHALL
be accepted and SHALL NOT filter the response.

#### Scenario: Several tenants loaded

- **WHEN** the snapshot holds three tenants and the endpoint is called
- **THEN** the response is a JSON array with those three tenants

#### Scenario: Empty snapshot

- **WHEN** no tenant is loaded and the endpoint is called
- **THEN** the response is `200` with `[]`

#### Scenario: Search parameter supplied

- **WHEN** the endpoint is called with `search=status=ACTIVE`
- **THEN** every tenant of the snapshot is returned, unfiltered

### Requirement: Get one tenant by identifier

`GET /api/v4/tenant-manager/manage/tenants/{objectId}` SHALL match the path value against a tenant's `externalId`. The
response SHALL carry the tenant representation with both `services` and `routes` filled. A value that is not a UUID SHALL
answer `400` with the body `{"errorMessage":"ObjectId = <value> is not valid"}`. A UUID that matches no tenant, including a
tenant served without an `externalId`, SHALL answer `404` with the body
`Tenant with objectId = <value> was not found`.

#### Scenario: Known identifier

- **WHEN** the path value is the `externalId` of a loaded tenant
- **THEN** the response is `200` with that tenant

#### Scenario: Value is not a UUID

- **WHEN** the path value is `foobar`
- **THEN** the response is `400` with `{"errorMessage":"ObjectId = foobar is not valid"}`

#### Scenario: Unknown identifier

- **WHEN** the path value is a UUID that no loaded tenant carries
- **THEN** the response is `404` with `Tenant with objectId = <value> was not found`

### Requirement: Resolve a tenant by DNS name

`GET /api/v4/tenant-manager/registration/tenants?dns={dns}` SHALL answer `200` with `text/plain;charset=UTF-8` holding the
bare `externalId` of the tenant whose `name` equals the parameter ignoring case. The body SHALL carry no quotes and no
trailing newline. When nothing matches, when the matched tenant's `externalId` is empty, or when `dns` is absent or
empty, the endpoint SHALL answer `404` with an empty body.

#### Scenario: Match on name

- **WHEN** `dns` equals a loaded tenant's `name`
- **THEN** the response is `200 text/plain` with that tenant's `externalId`

#### Scenario: Match ignores case

- **WHEN** `dns` differs from a loaded tenant's `name` only by letter case
- **THEN** the response is that tenant's `externalId`

#### Scenario: No match

- **WHEN** `dns` equals no loaded tenant's `name`
- **THEN** the response is `404` with an empty body

#### Scenario: Matched tenant has no externalId

- **WHEN** `dns` matches a tenant whose `externalId` is empty
- **THEN** the response is `404` with an empty body

#### Scenario: Duplicate name in the file

- **WHEN** two loaded tenants carry the same `name` and `dns` equals it
- **THEN** the response is `200` with the `externalId` of the first of them in file order
- **AND** the tenant list still shows both entries, because duplicates are served as written rather than rejected or
  deduplicated

#### Scenario: Parameter omitted

- **WHEN** the endpoint is called without `dns`
- **THEN** the response is `404` with an empty body

### Requirement: Tenant representation

A returned tenant SHALL carry `externalId`, `name`, `namespace`, `status`, `services` and `routes`. `status` SHALL always
be `ACTIVE`. Every field SHALL be present in the JSON and SHALL never be `null`: a string the tenants file leaves out
SHALL be served as an empty string, and an empty service or route list SHALL be `[]`. The removed `domainName` field
SHALL NOT appear in the response.

#### Scenario: Tenant with every field set

- **WHEN** a tenant has `externalId`, `name` and `namespace`
- **THEN** all six fields appear with `status` equal to `ACTIVE`, `services` and `routes` as arrays, and no `domainName`

#### Scenario: Tenant without namespace

- **WHEN** a loaded tenant has no `namespace`
- **THEN** `namespace` appears as an empty string and the other fields keep their values

#### Scenario: Tenant without externalId

- **WHEN** a tenant is served without an `externalId`
- **THEN** `externalId` appears as an empty string and the remaining fields keep their values

#### Scenario: No null in the response

- **WHEN** any tenant is returned by the list or the by-id endpoint
- **THEN** the JSON carries no `null` and no field is omitted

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
