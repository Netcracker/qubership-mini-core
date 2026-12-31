# Design

## Context

See `proposal.md` - Why. Today `lib.RunService` registers the tenant routes only inside the
`declarative.tenant.enabled` block, right after `tenantService.Start(ctx)`, and panics when `Start` returns an error.
The Fiber app already has an error handler (`config.FiberErrorHandler`) that turns an error into the standard JSON
error body; a handler that returns `config.ErrInternalServerError` produces the 500 body.

## Goals / Non-Goals

- Goal: keep the process alive and make every tenant-manager path answer 500 when the store failed to start.
- Non-Goal: recovering the store later, retrying `Start`, or degrading the watch stream differently from the read API.

## Decisions

- **Register the tenant routes unconditionally in declarative mode.** The tenant service and STOMP server are built
  before `Start`, so they exist even when `Start` fails. On failure the error is logged into a `tenantStartErr`
  variable instead of panicking. A small `tenantAvailable` middleware wraps the `/api/v4/tenant-manager` group: when
  `tenantStartErr != nil` it returns `config.ErrInternalServerError` (so `FiberErrorHandler` renders the standard 500
  body), otherwise it calls `c.Next()`.
  - Alternative: register a single catch-all on the group that answers 500. Rejected because the group prefix would
    also swallow unrelated paths and depends on route matching order; the middleware keeps the normal handlers in place
    and only gates them.
  - Alternative: not registering the routes at all on failure. Rejected: the paths would answer 404 or fall through to
    the config-server `/:application/:profile` routes, which hides the real problem.

## Risks / Trade-offs

- [A failed start never heals without a restart] → Acceptable: the failure is a broken mount or permissions, fixed by
  restarting the pod; the error stays in the logs.

## Migration Plan

None - behaviour changes only in the failure case.
