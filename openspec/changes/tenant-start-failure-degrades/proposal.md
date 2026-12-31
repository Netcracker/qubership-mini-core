# Proposal

## Why

In declarative mode a tenants file that cannot be read or followed at startup makes `core-legacy-api` panic, so the pod
restarts in a loop and the config-server API and health probes it shares the process with go down too. A broken
tenants mount should only break the tenant-manager API, not the whole service.

## What Changes

- When `tenantService.Start` fails, `core-legacy-api` logs the error and keeps running: config-server endpoints, probes
  and shutdown behave as usual.
- The four `/api/v4/tenant-manager/...` read endpoints and the watch endpoints (`/watch/info`, `/watch`, `/watch/*`) are
  still registered but answer `500` (the standard error body of the service) while the tenant store is unavailable.
- The error is logged at startup; a tenant store that started normally behaves exactly as before.

## Capabilities

### New Capabilities

### Modified Capabilities

- `tenant-manager-declarative-mode`: a startup failure of the tenant store no longer stops the process, and in that state
  the tenant-manager paths answer `500`.

## Impact

- `core-legacy-api/core-legacy-api-service/lib/runner.go` only; no public API change for healthy deployments.
