# Spec Delta

## ADDED Requirements

### Requirement: A tenant store that cannot start degrades tenant-manager only

With `DECLARATIVE_TENANT_ENABLED=true` and a tenants file that cannot be loaded or followed at startup, the process SHALL
log the failure and keep serving: the config-server API, probe endpoints and shutdown SHALL behave as with a healthy
store. While the store is unavailable every tenant-manager path, including the watch endpoints, SHALL answer `500` with
the error body of the service, instead of the process stopping.

#### Scenario: Startup failure is logged and the process survives

- **WHEN** the process starts with `DECLARATIVE_TENANT_ENABLED=true` and the tenant store fails to start
- **THEN** the error SHALL be logged and the process SHALL NOT terminate
- **AND** config-server endpoints and probes SHALL answer as usual

#### Scenario: Tenant-manager paths answer 500 while the store is unavailable

- **WHEN** the tenant store failed to start
- **AND** a client sends `GET /api/v4/tenant-manager/manage/tenants`, `GET /api/v4/tenant-manager/manage/tenants/{objectId}`,
  `GET /api/v4/tenant-manager/registration/tenants`, `GET /api/v4/tenant-manager/registration/tenants/{id}/name`,
  `GET /api/v4/tenant-manager/watch/info` or requests an upgrade on `/api/v4/tenant-manager/watch`
- **THEN** the answer SHALL be `500` with the standard error body (`status` 500, `error` `Internal Server Error`, `path`)

#### Scenario: Paths outside tenant-manager are unaffected

- **WHEN** the tenant store failed to start and the process is still running
- **THEN** a path that is neither a tenant-manager path nor a config-server path SHALL NOT answer `500` on behalf of the
  tenant store
