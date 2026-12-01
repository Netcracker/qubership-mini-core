package tenant

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiff(t *testing.T) {
	first := Tenant{ExternalID: "aaa", Name: "first", DomainName: "first.example", Namespace: "ns-1"}
	second := Tenant{ExternalID: "bbb", Name: "second"}

	tests := []struct {
		name     string
		previous []Tenant
		current  []Tenant
		expected []Tenant
	}{
		{
			name:     "appeared tenant",
			previous: []Tenant{first},
			current:  []Tenant{first, second},
			expected: []Tenant{second},
		},
		{
			name:     "changed name",
			previous: []Tenant{first},
			current:  []Tenant{{ExternalID: "aaa", Name: "renamed", DomainName: "first.example", Namespace: "ns-1"}},
			expected: []Tenant{{ExternalID: "aaa", Name: "renamed", DomainName: "first.example", Namespace: "ns-1"}},
		},
		{
			name:     "changed domainName",
			previous: []Tenant{first},
			current:  []Tenant{{ExternalID: "aaa", Name: "first", DomainName: "other.example", Namespace: "ns-1"}},
			expected: []Tenant{{ExternalID: "aaa", Name: "first", DomainName: "other.example", Namespace: "ns-1"}},
		},
		{
			name:     "changed namespace",
			previous: []Tenant{first},
			current:  []Tenant{{ExternalID: "aaa", Name: "first", DomainName: "first.example", Namespace: "ns-2"}},
			expected: []Tenant{{ExternalID: "aaa", Name: "first", DomainName: "first.example", Namespace: "ns-2"}},
		},
		{
			name:     "unchanged file",
			previous: []Tenant{first, second},
			current:  []Tenant{first, second},
		},
		{
			name:     "removed tenant produces nothing",
			previous: []Tenant{first, second},
			current:  []Tenant{first},
		},
		{
			name:     "empty previous file",
			previous: nil,
			current:  []Tenant{first},
			expected: []Tenant{first},
		},
		{
			name:     "empty current file",
			previous: []Tenant{first},
			current:  nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			events := diff(test.previous, test.current)
			require.Len(t, events, len(test.expected))

			for i, expected := range test.expected {
				assert.Equal(t, typeModified, events[i].Type)
				assert.Equal(t, []Tenant{expected}, events[i].Tenants)
			}
		})
	}
}

func TestDiffKeysTenantsByExternalIDIgnoringCase(t *testing.T) {
	events := diff(
		[]Tenant{{ExternalID: "38DD47AB-487F-4521-B74F-795FC41D5DE0", Name: "default"}},
		[]Tenant{{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "default"}},
	)
	assert.Empty(t, events, "the same tenant in another letter case is not a modification")
}

func TestDiffFallsBackToTheNameWhenThereIsNoExternalID(t *testing.T) {
	// Without an externalId the name is the identity, so a namespace change on the same name is a modification.
	events := diff(
		[]Tenant{{Name: "default", Namespace: "ns-1"}},
		[]Tenant{{Name: "DEFAULT", Namespace: "ns-1"}},
	)
	require.Len(t, events, 1, "the name the clients receive changed, so the tenant is announced again")
	assert.Equal(t, "DEFAULT", events[0].Tenants[0].Name)

	events = diff(
		[]Tenant{{Name: "default", Namespace: "ns-1"}},
		[]Tenant{{Name: "default", Namespace: "ns-2"}},
	)
	require.Len(t, events, 1)
}

func TestEventBodyIsOneLine(t *testing.T) {
	body := eventBody(modifiedEvent(Tenant{
		ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0",
		Name:       "default",
		DomainName: "default.example",
		Namespace:  "ns",
		Status:     StatusActive,
	}))

	assert.NotContains(t, string(body), "\n", "the clients keep only the last line of a body")

	var received event
	require.NoError(t, json.Unmarshal(body, &received))
	assert.Equal(t, typeModified, received.Type)
	assert.NotContains(t, string(body), "null")
}
