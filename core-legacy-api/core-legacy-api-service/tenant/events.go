package tenant

import (
	"encoding/json"
	"strings"
)

// The event types the tenant channel carries. The clients also know CREATED and DELETED; a tenant that appears is
// announced as MODIFIED because the MaaS client drops CREATED, and nothing is deleted here.
const (
	typeSubscribed = "SUBSCRIBED"
	typeModified   = "MODIFIED"
)

// event is one frame body on the tenant channel. It must stay one line of JSON: the clients keep only the last line of
// a body.
type event struct {
	Type    string   `json:"type"`
	Tenants []Tenant `json:"tenants"`
}

func subscribedEvent(tenants []Tenant) event {
	return event{Type: typeSubscribed, Tenants: tenants}
}

func modifiedEvent(tenant Tenant) event {
	return event{Type: typeModified, Tenants: []Tenant{tenant}}
}

// diff returns one event per tenant that appeared or changed. A tenant that leaves the file produces nothing: tenants
// are not deleted, so a removal is visible only in the next SUBSCRIBED snapshot. A reload with identical content
// produces nothing.
func diff(previous, current []Tenant) []event {
	before := index(previous)
	events := make([]event, 0, len(current))

	for _, tenant := range current {
		old, existed := before[tenantKey(tenant)]
		if !existed || old.Name != tenant.Name || old.DomainName != tenant.DomainName || old.Namespace != tenant.Namespace {
			events = append(events, modifiedEvent(tenant))
		}
	}
	return events
}

func index(tenants []Tenant) map[string]Tenant {
	index := make(map[string]Tenant, len(tenants))
	for _, tenant := range tenants {
		index[tenantKey(tenant)] = tenant
	}
	return index
}

// tenantKey identifies a tenant across reloads: the external id, or the name when the file has none.
func tenantKey(tenant Tenant) string {
	if tenant.ExternalID != "" {
		return strings.ToLower(tenant.ExternalID)
	}
	return "name:" + strings.ToLower(tenant.Name)
}

// eventBody renders an event as the single line the clients parse.
func eventBody(e event) []byte {
	body, _ := json.Marshal(e)
	return body
}
