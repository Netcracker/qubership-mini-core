# Tasks

## 1. The flag value

Requirements: The declarative tenant flag

- [x] 1.1 Add `DECLARATIVE_TENANT_ENABLED: false` to `values.yaml` with a comment stating both modes
- [x] 1.2 Add the boolean property to `values.schema.json`, default `false`
- [x] 1.3 Export `DECLARATIVE_TENANT_ENABLED` in `templates/deployment.yaml`; verify with `helm template` that it renders
      as `false` by default and `true` when set

## 2. The startup gate

Requirement: The tenant API exists only in declarative mode

- [x] 2.1 Read `configloader.GetKoanf().Bool("declarative.tenant.enabled")` once in `lib/runner.go`
- [x] 2.2 When it is false, skip `tenant.NewStore()`, the watcher goroutine and `registerTenantEndpoints`, so no tenant
      route is registered and the five paths answer 404

## 3. The chart guards

Requirement: The chart publishes nothing tenant-related in legacy mode

- [x] 3.1 Guard `Service/tenant-manager` in `templates/service.yaml` with the flag
- [x] 3.2 Guard the satellite stub in `templates/servicestub.yaml` with the flag
- [x] 3.3 Guard `templates/routeconfiguration-mesh.yaml` with the flag
- [x] 3.4 Guard `templates/httproute.yaml` with the flag
- [x] 3.5 Verify with `helm template` that legacy mode renders no tenant object in either mesh type, on a baseline and on
      a satellite, and that declarative mode renders the same objects as before this change

## 4. Documentation

- [x] 4.1 Add the flag to the gateway-routes section of `core-legacy-api/docs/07-tenant-manager-read-api.md`: what it
      means, its default, and that legacy mode leaves the API and the name to the original services

## 5. Verification

- [x] 5.1 `helm lint` passes
- [x] 5.2 `gofmt`, `go build ./...`, `go vet ./...` and `go test ./...` pass

## Out of scope

- The site-management API of declarative mode.
- Flipping the flag in any environment, and removing the legacy services.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-declarative-mode` once the review is satisfied.
