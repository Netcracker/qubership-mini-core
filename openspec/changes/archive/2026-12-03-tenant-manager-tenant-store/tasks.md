# Tasks

## 1. One list in the store

- [ ] 1.1 Replace the `snapshot` type and its two indices with `atomic.Pointer[[]Tenant]`; `List` returns a copy
- [ ] 1.2 `ByExternalID` and `ByDNS` scan the list, taking the last matching entry; `ByDNS` tries `name` first, then
      `domainName`, as the spec states
- [ ] 1.3 Keep the reload behaviour: a read or parse failure leaves the previous list, and the diff is published after
      the swap

## 2. One identity

- [ ] 2.1 Key the diff by the lowercased `externalId` and drop the fallback to `name`
- [ ] 2.2 Skip entries without an `externalId` in the diff, so two of them cannot stand in for one another
- [ ] 2.3 Update the tests: the fallback test becomes "an entry without an externalId produces no event"

## 3. Event body

- [ ] 3.1 `eventBody` returns the encoder's error; the session logs it and drops that frame instead of sending an empty
      body

## 4. Handler placement

- [ ] 4.1 Move `Watch` to `controller.go`; `watch.go` keeps the hub, the session and the writer

## 5. Verification

- [ ] 5.1 `gofmt`, `go build ./...`, `go vet ./...`, `go test ./... -race` pass
- [ ] 5.2 `helm template` unchanged in both mesh types with the flag on and off; the package change does not touch the chart
- [ ] 5.3 `openspec validate --specs --strict` passes after archiving

## Workflow follow-up

- Archive the change once the review is satisfied; the `Change events` requirement is already in
  `openspec/specs/tenant-manager-watch/spec.md`, so the archive updates it in place.
