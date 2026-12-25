# Design: One list, one identity

## D1. One immutable list behind an atomic pointer

`Store` keeps `atomic.Pointer[[]Tenant]`. A reload parses the file, swaps the pointer, and only then publishes the diff,
so a subscriber never receives an event about a list older than the one it holds. `List` returns a copy; the behaviour on
a read or parse failure is unchanged: the previous list stays.

Rejected: the `snapshot` struct with `byExternalID` and `byDNS`. Both maps existed to avoid a scan per request, but they
are a second copy of the same data to keep correct - the empty-name entry that used to land in `byDNS[""]` came from
exactly that duplication - and the list is tens of entries, scanned once per request. With the maps gone, `snapshot` has
one field and no methods, so the type has no reason to exist.

`ByDNS` keeps the spec's precedence explicitly: it scans for a `name` match first and only then for a `domainName` match,
and both take the last matching entry. The old map gave that answer only by accident of insertion order, so a file where
an earlier tenant's `name` and a later tenant's `domainName` are equal used to answer with the later tenant even though
the spec says `name` wins.

## D2. The externalId is the identity

The file always sets it, and it is already the key of `GET /manage/tenants/{objectId}` and the value the consumers store,
so keying the diff by it is the same decision the API makes everywhere else. The fallback to `name` is removed rather
than kept for a file that does not exist.

An entry without an `externalId` is still listed - the read API serves entries as written - but the diff skips it: two
such entries would share the empty key and one would silently stand in for the other. The stream says nothing about a
tenant it cannot identify.

## D3. A frame is not sent when its body cannot be encoded

`json.Marshal` of `event` cannot fail for the current shapes, but the error was discarded, which means a later field of an
unsupported type would turn every frame into an empty body without a trace. `eventBody` now returns the error, `send`
logs it and drops that one frame, and the session keeps running.

## D4. The handler moves, the session stays

`Watch` moves to `controller.go` with the other four handlers. `watch.go` keeps the hub, the session, the writer and the
SockJS frame construction. The split is by role: handlers answer a request, the machinery serves a connection.

## Risks

- A file with an entry without `externalId` used to announce that entry keyed by name; it no longer does. Nothing the
  deployment writes relies on it.
- A scan per lookup is O(n); with n in the tens and a JSON body per response it is not measurable.
