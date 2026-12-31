## 1. Runner

- [x] 1.1 In `lib/runner.go`, replace the panic on `tenantService.Start` failure with a logged `tenantStartErr`, register the `/api/v4/tenant-manager` routes regardless and guard them with a middleware that returns `config.ErrInternalServerError` while `tenantStartErr != nil`.

## 2. Tests

- [x] 2.1 Extract the group middleware into `tenantGuard` and add a test that a failed start answers 500 with the standard error body on the read and watch paths, while other paths are unaffected.
- [x] 2.2 Run `go test ./lib/ ./tenant/...` and `go vet ./lib/ ./tenant/...` in `core-legacy-api-service`.
