# Proposal

## Why

Cloud Core and BSS services resolve their tenant through a few read-only tenant-manager endpoints. Deployments that
replace tenant-manager with `qubership-mini-core` need those reads answered, otherwise the consumers cannot map a
namespace, a DNS name or an `externalId` to a tenant. Deployments in which the tenants are already provisioned by
orchestration do not need a tenant lifecycle: they need the three reads that consumers actually call.

## What Changes

- Add a read-only tenant source that reads an optional JSON file mounted from a ConfigMap
  (`tenants.json`, mounted at `/etc/tenants/`) and keeps it in memory.
- Serve the tenants from that snapshot on the three endpoints consumers use:
  - `GET /api/v4/tenant-manager/manage/tenants` - all tenants;
  - `GET /api/v4/tenant-manager/manage/tenants/{objectId}` - one tenant;
  - `GET /api/v4/tenant-manager/registration/tenants?dns={dns}` - tenant `externalId` by DNS name, `text/plain`.
- Return only the fields the snapshot holds: `externalId`, `name`, `domainName`, `namespace`, and a constant
  `status` of `ACTIVE`. Every field is always present and never `null`; a value the file leaves out is served as an empty
  string.
- Watch the mount directory for changes and swap the snapshot without a restart; a periodic re-read backs the watch up.
  The file is optional: without it the service runs with an empty tenant list and the endpoints answer an empty list and
  `404`.
- Mount the tenant list from the deployment: the chart declares an optional volume for the `<SERVICE_NAME>-tenants`
  ConfigMap at `/etc/tenants`, which the platform that owns the tenant list provides. The chart renders no ConfigMap and
  adds no values for it.

Not included, and deliberately so: tenant creation, activation, suspension, update and deletion; the tenant change
stream (`/watch`); the per-field registration endpoints (`/name`, `/domainName`, `/namespace`), the composite namespace
list and the assets API. No endpoint returns `objectId`: it does not exist in the tenant data.

Correction after this change was written: `/name` does have a consumer - identity-provider calls it through the internal
gateway. `../tenant-manager-name-lookup` adds that endpoint to the same capability; `/domainName` and `/namespace` stay
out.

## Capabilities

### New Capabilities

- `tenant-manager-read-api`: the read-only tenant API - the tenant snapshot source, its refresh behavior, the three
  GET endpoints, their matching rules, status codes, media types and the tenant field contract.

### Modified Capabilities

- none.

## Impact

- `core-legacy-api/core-legacy-api-service`: new `tenant` package (loader, snapshot store, file watcher, HTTP handlers,
  tests), route registration in `lib/runner.go`, `github.com/fsnotify/fsnotify` becomes a direct dependency.
- `core-legacy-api/helm-templates/core-legacy-api`: a `tenants` volume and an `/etc/tenants` mount in `deployment.yaml`
  for the `<SERVICE_NAME>-tenants` ConfigMap that the deployment provides. The volume is `optional: true` and the chart
  neither renders the ConfigMap nor exposes values for it, so a deployment without it still starts.
- Consumers of the three endpoints: unchanged; the response shape they read today is preserved.
- No Consul, database or other persistent storage is involved; the tenants are configuration.
