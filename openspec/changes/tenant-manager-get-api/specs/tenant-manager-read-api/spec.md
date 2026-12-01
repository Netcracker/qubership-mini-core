# Spec Delta

## Purpose

Answers the read-only tenant-manager lookups that Cloud Core and BSS consumers perform, from a tenant list supplied as
mounted configuration instead of a tenant-manager database.

## ADDED Requirements

### Requirement: Tenant snapshot from an optional mounted file

On start the service SHALL load the tenant snapshot from the JSON file at the configured path, `/etc/tenants/tenants.json`
by default. The file is optional: when it is absent or its content cannot be parsed, the service SHALL start with an
empty snapshot, log a warning and keep serving requests.

#### Scenario: Tenants file present

- **WHEN** the service starts and the file holds a JSON array of tenants
- **THEN** those tenants are served by the tenant endpoints

#### Scenario: Tenants file absent

- **WHEN** the service starts and the file does not exist
- **THEN** the service starts normally with an empty snapshot and logs a warning

#### Scenario: Tenants file malformed at start

- **WHEN** the file exists but does not contain a valid JSON array
- **THEN** the service starts with an empty snapshot and logs a warning

#### Scenario: Tenants file malformed on reload

- **WHEN** the file is replaced with content that cannot be parsed
- **THEN** the last successfully loaded snapshot is kept and a warning is logged

### Requirement: Unserviceable entries are excluded

An entry SHALL be left out of the snapshot, with a warning naming the entry, when its `name` is empty, when its
`externalId` repeats a non-empty `externalId` of an earlier entry, or when its `name` or `domainName` equals, ignoring
case, the `name` or `domainName` of another entry. Every other entry SHALL be served, including an entry without an
`externalId`.

#### Scenario: Entry without name

- **WHEN** an entry has no `name` or an empty one
- **THEN** that entry is not served and a warning is logged

#### Scenario: Entry without externalId

- **WHEN** an entry has no `externalId` or an empty one
- **THEN** that entry is served with an empty `externalId`

#### Scenario: Duplicate externalId

- **WHEN** two entries carry the same non-empty `externalId`
- **THEN** only the first is served

#### Scenario: Name collides with another tenant's domainName

- **WHEN** one entry's `name` equals another entry's `domainName`, ignoring case
- **THEN** the later entry is not served and a warning is logged

#### Scenario: Valid neighbours survive

- **WHEN** a file mixes valid entries with entries that are excluded
- **THEN** all valid entries are served

### Requirement: Snapshot follows file changes without restart

The service SHALL re-read the tenants file when the directory it lives in reports a change, and again on a fallback
interval, and SHALL replace the served snapshot atomically so that concurrent requests see either the old or the new
snapshot.

#### Scenario: Tenant added to the file

- **WHEN** an entry is added to the mounted file
- **THEN** a subsequent list request includes it without restarting the service

#### Scenario: Tenant removed from the file

- **WHEN** an entry is removed from the mounted file
- **THEN** a subsequent list request no longer includes it

#### Scenario: Failure during reload

- **WHEN** a change makes the file unreadable
- **THEN** requests keep being served from the last successfully loaded snapshot

### Requirement: List all tenants

`GET /api/v4/tenant-manager/manage/tenants` SHALL answer `200` with a JSON array holding every tenant of the snapshot, and
`[]` when the snapshot is empty. The `search` and `routes` query parameters SHALL be accepted and SHALL NOT filter or
change the response.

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

`GET /api/v4/tenant-manager/manage/tenants/{objectId}` SHALL match the path value against a tenant's `externalId`. A value
that is not a UUID SHALL answer `400` with the body `{"errorMessage":"ObjectId = <value> is not valid"}`. A UUID that
matches no tenant, including a tenant served without an `externalId`, SHALL answer `404` with the body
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
bare `externalId` of the tenant whose `name`, or failing that whose `domainName`, equals the parameter ignoring case. The
body SHALL carry no quotes and no trailing newline. When nothing matches, when the matched tenant's `externalId` is empty,
or when `dns` is absent or empty, the endpoint SHALL answer `404` with an empty body.

#### Scenario: Match on name

- **WHEN** `dns` equals a loaded tenant's `name`
- **THEN** the response is `200 text/plain` with that tenant's `externalId`

#### Scenario: Match on domainName

- **WHEN** `dns` equals no `name` but equals a loaded tenant's `domainName`
- **THEN** the response is `200 text/plain` with that tenant's `externalId`

#### Scenario: Match ignores case

- **WHEN** `dns` differs from a loaded tenant's `name` only by letter case
- **THEN** the response is that tenant's `externalId`

#### Scenario: No match

- **WHEN** `dns` equals neither a `name` nor a `domainName`
- **THEN** the response is `404` with an empty body

#### Scenario: Matched tenant has no externalId

- **WHEN** `dns` matches a tenant whose `externalId` is empty
- **THEN** the response is `404` with an empty body

#### Scenario: Parameter omitted

- **WHEN** the endpoint is called without `dns`
- **THEN** the response is `404` with an empty body

### Requirement: Tenant representation

A returned tenant SHALL carry exactly `externalId`, `name`, `domainName`, `namespace` and `status`. `status` SHALL always
be `ACTIVE`. Every field SHALL be present in the JSON and SHALL never be `null`: a value the tenants file leaves out SHALL
be served as an empty string. `name` SHALL never be empty, because an entry without it is not served.

#### Scenario: Tenant with every field set

- **WHEN** a tenant has `externalId`, `name`, `domainName` and `namespace`
- **THEN** all five fields appear with `status` equal to `ACTIVE`

#### Scenario: Tenant without domainName and namespace

- **WHEN** a loaded tenant has neither `domainName` nor `namespace`
- **THEN** both appear as empty strings and the other three fields keep their values

#### Scenario: Tenant without externalId

- **WHEN** a tenant is served without an `externalId`
- **THEN** `externalId` appears as an empty string and the remaining fields keep their values

#### Scenario: No null in the response

- **WHEN** any tenant is returned by the list or the by-id endpoint
- **THEN** the JSON carries no `null` and no field is omitted
