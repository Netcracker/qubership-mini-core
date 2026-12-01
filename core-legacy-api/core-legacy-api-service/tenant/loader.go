package tenant

import (
	"encoding/json"
	"os"
)

// entry is the on-disk shape of one tenant. It carries only what the file may define: status is not read from the file,
// so a stray "status" key there cannot make a tenant look suspended.
type entry struct {
	ExternalID string `json:"externalId"`
	Name       string `json:"name"`
	DomainName string `json:"domainName"`
	Namespace  string `json:"namespace"`
}

// load reads the tenants file and returns its entries as tenants. Entries are served as the file writes them: nothing is
// checked, filtered or reordered.
func load(path string) ([]Tenant, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parse(data)
}

func parse(data []byte) ([]Tenant, error) {
	var entries []entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}

	tenants := make([]Tenant, 0, len(entries))
	for _, e := range entries {
		tenants = append(tenants, Tenant{
			ExternalID: e.ExternalID,
			Name:       e.Name,
			DomainName: e.DomainName,
			Namespace:  e.Namespace,
			Status:     StatusActive,
		})
	}
	return tenants, nil
}
