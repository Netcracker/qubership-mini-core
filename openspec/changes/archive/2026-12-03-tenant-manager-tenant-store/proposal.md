# Proposal: Key tenant events by externalId and simplify the store

## Why

The tenants file always sets `externalId`: it is the value every lookup matches on, it is what the consumers identify a
tenant with, and the deployment writes it. Two pieces of code still assumed it could be missing:

- the change-stream diff fell back to the `name` as the identity of a tenant without an `externalId`, which no real file
  exercises and which would make two such entries indistinguishable;
- the snapshot carried `byExternalID` and `byDNS` maps, built so a lookup does not scan the list. With a list of tens of
  entries and a scan that costs nothing next to JSON encoding, the maps are a second representation of the same data that
  has to be kept in step with the first.

Two smaller things in the same package: the event body threw away the encoder's error, and the `Watch` handler lived in
`watch.go` while every other handler lives in `controller.go`.

## What Changes

- The change stream SHALL identify a tenant by its `externalId` only, and SHALL not announce an entry that has none.
- The store SHALL keep one immutable `[]Tenant` behind an atomic pointer, with `List`, `ByExternalID` and `ByDNS`
  scanning it; the snapshot type and its indices go away.
- The event body SHALL report an encoding failure to its caller, which logs and drops that frame instead of sending a
  body with a null value.
- The `Watch` handler SHALL live with the other handlers in `controller.go`; the session and hub machinery stays in
  `watch.go`.

## In scope

- `tenant/store.go`, `tenant/events.go`, `tenant/watch.go`, `tenant/controller.go` and the tests of the three.
- The `Change events` requirement of the `tenant-manager-watch` spec, which now states the identity.

## Non-goals

- The served payload, the endpoints, the framing, the SockJS keep-alive and the subscriber policy: unchanged.
- Any change to what a lookup returns for a valid file.
- Performance work on lookups; a scan over the tenant list is not a cost worth a second representation.

## Compatibility

- Identical responses for every file the deployment produces, i.e. every file whose entries carry an `externalId`.
- A file that leaves an `externalId` out still lists that entry, but the stream no longer announces it; before, it
  announced it keyed by name.
