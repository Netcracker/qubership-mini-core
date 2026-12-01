package tenant

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTenantJSONShape(t *testing.T) {
	payload, err := json.Marshal(Tenant{Name: "default", Status: StatusActive})
	require.NoError(t, err)

	assert.Equal(t,
		`{"externalId":"","name":"default","domainName":"","namespace":"","status":"ACTIVE"}`,
		string(payload))

	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(payload, &fields))
	assert.Len(t, fields, 5)
	assert.NotContains(t, fields, "objectId")
	assert.NotContains(t, string(payload), "null")
}

func TestTenantJSONWithEveryFieldSet(t *testing.T) {
	payload, err := json.Marshal(Tenant{
		ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0",
		Name:       "default",
		DomainName: "api-spec-probe",
		Namespace:  "junit-in-k8s",
		Status:     StatusActive,
	})
	require.NoError(t, err)

	assert.JSONEq(t, `{
		"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0",
		"name": "default",
		"domainName": "api-spec-probe",
		"namespace": "junit-in-k8s",
		"status": "ACTIVE"
	}`, string(payload))
}
