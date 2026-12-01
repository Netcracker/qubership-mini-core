# Proposal: Serve the tenant-manager API only in declarative tenant mode

Jira: CPCAP-17119

## Why

`core-legacy-api` now serves the tenant-manager read API and its `/watch` stream, and its chart publishes the
`tenant-manager` Service and the gateway routes for them. That is only correct on an environment that runs in
**declarative tenant mode**, where tenants are declared by the deployment and the `tenant-manager` microservice is not
installed, so nothing else can answer those paths.

On any other environment the real `tenant-manager` and `site-management` services are deployed and own those paths and
that Service name. Shipping our API there would clash with them: two Services named `tenant-manager`, two sets of routes
for `/api/v4/tenant-manager`, and a read API answering from a tenant file the deployment did not create.

## What Changes

A feature flag, `DECLARATIVE_TENANT_ENABLED`, decides whether this service is the tenant-manager API at all:

- **Flag off (default).** The process registers no tenant endpoint and starts no watcher, so
  `/api/v4/tenant-manager/...` answers 404 as if the feature did not exist. The chart renders no `tenant-manager`
  Service, no Core `Mesh` resource and no Istio `HTTPRoute` for it. The legacy `tenant-manager` and `site-management`
  services own everything, exactly as before the tenant-manager replacement work.
- **Flag on.** The process serves the four read paths and `/watch` from the declared tenant list, and the chart renders
  the `tenant-manager` Service and the routes for them, as specified by `../tenant-manager-get-api`,
  `../tenant-manager-watch` and `../tenant-manager-gateway-routes`.

The flag is one chart value with the boolean default `false`, validated by `values.schema.json`, exported to the process
environment, and read once at startup with `configloader`. Chart and process therefore cannot disagree.

## In scope

- `DECLARATIVE_TENANT_ENABLED` in `values.yaml`, `values.schema.json` and the Deployment environment.
- The startup gate in `lib/runner.go`: no store, no watcher, no tenant endpoints when the flag is off.
- The same flag as a guard on the `tenant-manager` Service, the satellite stub, the Core `Mesh` template and the Istio
  `HTTPRoute` template.
- A section in `core-legacy-api/docs/07-tenant-manager-read-api.md`.
- `helm template` verification of both flag states.

## Non-goals

- The site-management API, which the same mode also covers; it is a separate change and not served here yet.
- Any change to the tenant list source, the payload or the watch protocol: flag on behaves exactly as the existing
  changes specify.
- Removing the tenant code from the binary; it stays compiled and is switched on by the flag.
- Environment rollouts and flipping the flag in any deployment.

## Compatibility

- Default `false` keeps every existing deployment on its current behaviour; a declarative-mode environment sets the
  value explicitly.
- With the flag off the API is absent, not empty: the paths 404 because no handler is registered, which is what a
  consumer of the legacy service expects.
- The flag changes only what this service exposes. It is not a data migration and does not touch the tenants file.
