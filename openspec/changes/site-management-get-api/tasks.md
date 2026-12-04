# Tasks

## 1. Routes model

- [x] 1.1 Add `site/model.go` and `site/repository`: the `Route` and `Routes` types, `load` (absent file is empty,
      malformed file is an error, routes without `id` or `host` are dropped, `name` defaults to `id`), `For`,
      `TenantHosts`, `GeneralHosts`, `TrustedHosts`, `CloudCommon` and `URL`; verify with `model_test.go` and
      `repository/repository_test.go`.
- [x] 1.2 Add `site/config.go` with `site.routes.file`, `site.common.file` and `cloud.protocol`; verify defaults and
      environment overrides in `config_test.go`.

## 2. Endpoints

- [x] 2.1 Add `site/controller` with the nine handlers and `Register`; verify each answer, status and error body in
      `controller/controller_test.go`.
- [x] 2.2 Register the controller in `lib/runner.go` after the tenant endpoints; verify with the wiring test in
      `lib/runner_test.go`.
- [x] 2.3 Add the `site.routes.file` default to `application.yaml` and regenerate the swagger docs; verify the nine paths
      are in `docs/swagger.json` and that nothing else changed.
- [x] 2.4 Answer every other GET under `/api/v1` with `404` before the config-server routes can; verify with
      `TestEndpointsNotProvidedAreNotFound` and the wiring test, and by removing the catch-all to see both fail.

- [x] 2.5 Add `GetServiceName` and the derived service name. `GetRoutes`, `GetSite` and `Search` were added here and
      removed by 5.7 when no caller was found; their routes now answer the not-provided `404`.

- [x] 2.6 Return only the fields a caller needs, plus the identities a list needs. Keep the service `id`: the
      Control Panel header menu matches it against `service-portal` / `shopping-portal` (finding 2026-12-04, D12). Drop the
      keys no caller reads (service `description`, the trusted-hosts `tenants` list and per-tenant `tenant` key, the scheme
      fields other than `tenantId` and `sites`, the cluster-route service annotation and `spec.to`); verify by dumping every
      endpoint's body and checking the keys against the tests (JSONEq on each endpoint).

## 3. Documentation

- [x] 3.1 Add `core-legacy-api/docs/08-site-management-read-api.md` and its README row; verify the endpoint table
      against `controller_test.go`.

## 4. Flag, Services and routes

- [x] 4.1 Register the tenant-manager and site-management APIs and start the tenants watcher only when
      `DECLARATIVE_TENANT_ENABLED` is true, and serve the site endpoints under `/api/v1`; verify with the tests in
      `lib/runner_test.go` for the flag unset, false and true (any case), and by breaking the gate to see the off-tests fail.
- [x] 4.2 (superseded by 4.5) Add `alias-services.yaml` (`site-management`, `tenant-manager`), `httproutes.yaml`, the helper predicates, the
      flag in `deployment.yaml`, and the values and schema entries; verify with `helm template` that the flag off renders
      the previous resources plus the environment variable only, the flag on renders both Services, the Istio mesh renders
      three `HTTPRoute`s, `BASELINE_ORIGIN` leaves only the site-management one, and `helm lint` passes in both modes.

- [x] 4.3 (rewritten by 4.5) Route `/api/v4/tenant-manager/manage/tenants/current/service/name` to `/api/v1/tenants/current/service/name` in the
      site-management `HTTPRoute`; verify with `helm template` that the rule is there and that the flag-off render is unchanged.
- [x] 4.4 Record that every endpoint is `permitAll` (D10) in the doc page, proposal, design and spec; verify the cost
      statement names the endpoints that needed a token.

## 5. Merge with the tenant-manager branch (2026-12-02)

- [x] 5.1 Adopt the tenant-manager conventions: the flag as a boolean, `Mesh` RouteConfiguration on Core, one HTTPRoute on Istio,
      a `site-management` Service with a satellite stub, and no tenant-manager Service or route here. Verify with
      `helm template` in the four combinations (flag off, flag on baseline, flag on satellite, each mesh) and `helm lint`.
- [x] 5.2 Serve both prefixes and the name alias without a rewrite, catch-alls last. Verify with the site tests and the
      declarative wiring tests (`lib/declarative_wiring_test.go`).
- [x] 5.3 Adapt the site package to the tenant store's `ByExternalID` lookup. Verify the site tests pass against a fixed
      tenant list.
- [ ] 5.4 Confirm with core-operator owners that two `RouteConfiguration` resources (tenant-manager and site-management) on the
      same gateway are merged, as the design assumes.
- [ ] 5.5 Run the flag-on chart in a dev namespace on both meshes and call every site-management endpoint through each gateway.
- [x] 5.6 Split the site package into separate `controller`, `service` and `repository` packages under `site`, keeping only
      the model and settings at the root. The controller imports only the service, holds no route knowledge and only
      translates HTTP; the service holds the rules and returns `service.Error`; the repository holds the source behind
      `RouteRepository`. The file-backed repository is the current source because `feat/tenant-manager-get-api` has no
      routes store; swap it when the store has one. Verify with `go build ./...` and `go test ./site/... ./lib/...`.
- [x] 5.7 Remove the read endpoints with no caller: `GET /routes`, `GET /routes/{tenantId}/site` and `GET /search`. The only
      references were site-management's own README, integration tests and policies; no descriptor, BSS-graph, cloud-admin or
      tenant-manager caller uses them. Verify they answer the not-provided `404` in
      `TestEndpointsNotProvidedAreNotFound` and regenerate the swagger docs.

## Workflow follow-up

- Archive the change with `openspec archive site-management-get-api` once the review is satisfied.
