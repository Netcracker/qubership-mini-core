## MODIFIED Requirements

### Requirement: Change events

On a reload that changes the tenants, the service SHALL send a `MODIFIED` event carrying the tenant for every tenant that
appears for the first time and for every tenant whose name, domain name or namespace changed. A tenant SHALL be
identified by its `externalId`, and an entry without one SHALL NOT produce an event: the file is expected to set it, and
two such entries could not be told apart. `CREATED` SHALL NOT be
sent: the MaaS client ignores it, so an appeared tenant would never reach that consumer. A reload that leaves the tenants
unchanged SHALL send nothing. A tenant that disappears from the file
SHALL NOT produce an event.

#### Scenario: Tenant added

- **WHEN** an entry is added to the tenants file and the service reloads it
- **THEN** every subscriber receives one `MODIFIED` event carrying that tenant

#### Scenario: Tenant changed

- **WHEN** a tenant's name, domain name or namespace changes in the file
- **THEN** every subscriber receives one `MODIFIED` event carrying the tenant with its new values

#### Scenario: Same externalId, other letter case

- **WHEN** an entry reappears with its `externalId` in another letter case and no other change
- **THEN** no event is sent

#### Scenario: Entry without an externalId

- **WHEN** an entry appears or changes in the file without an `externalId`
- **THEN** no event is sent, and the entry is still listed by the read API

#### Scenario: Content unchanged

- **WHEN** the file is rewritten with the same tenants
- **THEN** no event is sent

#### Scenario: Tenant removed

- **WHEN** an entry is removed from the file
- **THEN** no event is sent, and the next subscriber snapshot no longer lists it
