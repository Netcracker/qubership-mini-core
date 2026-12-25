# Tasks

## 1. Tenant name endpoint

- [x] 1.1 Add `Controller.GetTenantNameByExternalID`: look the tenant up through `Snapshot().ByExternalID`, answer `200`
      with the bare `name` or `404` with `There is no tenant with such id`, both as `application/json;charset=UTF-8`;
      verify with controller tests for a known id, an upper-case id, an unknown UUID, a malformed id, a tenant without
      `externalId` and an empty snapshot, asserting the exact body, the absence of a trailing newline and the content type.
      No UUID pre-check: a malformed id matches nothing, which is the same `404` tenant-manager's JAX-RS path conversion
      produces.
- [x] 1.2 Register `GET /api/v4/tenant-manager/registration/tenants/:id/name` in `registerTenantEndpoints` and in the
      controller test app, annotate the handler for swaggo, and regenerate `docs/` with the `go:generate` line of
      `server.go` (swag re-qualifies `model.ApplicationWithProfiles` with the module path; that rename was reverted to keep
      the diff to the new path); verify with `go build ./...`, `go test ./tenant/...` and the new path in
      `docs/swagger.yaml`. The service itself needs Consul at start, so the live `curl` of the earlier change was not
      repeated here: the handler tests drive the same routes and bodies.

## 2. Documentation and analysis

- [x] 2.1 Add the endpoint to `core-legacy-api/docs/07-tenant-manager-read-api.md`: a row in the endpoint table, a section
      with the request and both answers, `/name` removed from the list of absent paths, and identity-provider named as the
      consumer with its gateway; verify that every sample matches the fixtures the handler tests use.
- [x] 2.2 Record the correction in the consumer analysis: identity-provider calls this path, in the tenant-manager
      report's endpoint table and its section on the path, in the replacement review's list of unimplemented endpoints, and
      in the non-goal of `../tenant-manager-get-api`; verified that the table no longer shows the path without a consumer.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-name-lookup` once the review is satisfied.
