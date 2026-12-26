# Tasks

## 1. Move route data into tenant-manager

- [x] 1.1 Move the route model and settings from `site` to `tenant/routes`, the rules to `tenant/routes/service`, and
      keep `tenant/routes/repository` as the file source. Remove the `site` package, its controller and its service.
- [x] 1.2 Read common routes from the top-level `routes` array and tenant routes from `tenants[].routes` in
      `declarative.tenant.file`, and common hosts from `tenant.common.file`, still accepting `site.common.file`; keep
      `cloud.protocol` and make the files optional. Verify defaults and overrides in `tenant/routes/config_test.go` and
      the combined-file parsing, including nested tenant routes, in the route repository tests.

## 2. Fill existing tenant-manager responses

- [x] 2.1 Add `services` and `routes` to the existing tenant list and single-tenant response shape. The list fills
      `routes` only with `routes=true`; the detail read always fills it. Verify with `tenant/controller/routes_data_test.go`
      and `tenant/controller/controller_test.go`.
- [x] 2.2 Keep every tenant-manager endpoint and query parameter unchanged; add no route, service, identity-provider,
      current-service or service-name endpoint. Verify the only registered paths are the existing list, detail,
      registration, name and watch paths.

## 3. Remove site-management API

- [x] 3.1 Remove every site-management handler and keep only a `404` guard under `/api/v1` so those paths cannot fall
      through to a config-server application. Verify those paths answer `404` in `TestSiteManagementPathsAreGone` and
      the declarative wiring test.
- [x] 3.2 Update the declarative wiring tests to cover the existing tenant-manager paths with the flag unset, false and
      true.
- [x] 3.3 Remove `site-management-service.yaml`, `site-management-httproute.yaml` and
      `site-management-routeconfiguration-mesh.yaml`; leave the tenant-manager Service and routes unchanged.

## 4. Documentation

- [x] 4.1 Fold the route data into `core-legacy-api/docs/07-tenant-manager-read-api.md`, delete the site-management doc
      page, update the README and the values schema descriptions.
- [x] 4.2 Rewrite this change's proposal, design and spec for the unchanged tenant-manager API.
- [x] 4.3 Regenerate the Swagger docs and verify the site-management paths are gone while the tenant-manager paths stay
      exactly as before.

## 5. Verification

- [x] 5.1 Run `go test ./...` and `go build ./...` in `core-legacy-api-service` in an environment that can resolve the
      private dependencies. Linux CI runs the full `go test ./...` suite successfully and the Docker image build passes.
- [x] 5.2 Render the chart with the flag off and on for both mesh types; verify no site-management resource is rendered,
      the tenant-manager routes are unchanged, and `helm lint` passes.
- [x] 5.3 In a deployed declarative-tenant environment on the Core mesh, verify the tenant list/detail responses include
      the route data, registration lookups succeed, the `/watch` snapshot arrives through the internal gateway, and the
      removed site-management paths answer `404`. Istio route rendering remains covered by 5.2.

## Workflow follow-up

- Archive the change with `openspec archive site-management-get-api` once the review is satisfied.
