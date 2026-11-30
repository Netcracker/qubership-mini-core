package tenant

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
)

var logger = logging.GetLogger("TenantLoader")

// entry is the on-disk shape of one tenant in the mounted file. It carries only what the file may define: status is not
// read from the file, so a stray "status" key there cannot make a tenant look suspended.
type entry struct {
	ExternalID *string `json:"externalId"`
	Name       string  `json:"name"`
	DomainName *string `json:"domainName"`
	Namespace  *string `json:"namespace"`
}

// Load reads the tenants file at path and returns the entries that can be served. A read or parse failure is returned as
// an error so the caller can decide what to do with the previous snapshot; entries that cannot be served are dropped
// with a warning and do not fail the load.
func Load(path string) ([]Tenant, error) {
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

	return buildTenants(entries), nil
}

// buildTenants converts the file entries into tenants, dropping those that cannot be served:
// an entry without a name, an entry whose external id repeats an earlier one, and an entry whose name or domain name
// collides - case-insensitively, the way tenant-manager keeps them unique - with an earlier entry.
func buildTenants(entries []entry) []Tenant {
	tenants := make([]Tenant, 0, len(entries))
	externalIDs := make(map[string]struct{}, len(entries))
	names := make(map[string]struct{}, 2*len(entries))

	for i, e := range entries {
		if e.Name == "" {
			logger.Warnf("Skipping tenant entry %d: name is empty", i)
			continue
		}
		name := strings.ToLower(e.Name)

		externalID := normalize(e.ExternalID)
		externalKey := ""
		if externalID != "" {
			externalKey = externalIDKey(externalID)
		}
		if externalKey != "" {
			if _, duplicate := externalIDs[externalKey]; duplicate {
				logger.Warnf("Skipping tenant entry %d (%q): externalId %s is used by an earlier entry", i, e.Name, externalID)
				continue
			}
		}

		if _, duplicate := names[name]; duplicate {
			logger.Warnf("Skipping tenant entry %d: name %q is used by an earlier entry", i, e.Name)
			continue
		}
		domainName := normalize(e.DomainName)
		domainKey := strings.ToLower(domainName)
		if domainKey != "" {
			if _, duplicate := names[domainKey]; duplicate {
				logger.Warnf("Skipping tenant entry %d: domainName %q is used by an earlier entry", i, domainName)
				continue
			}
		}

		names[name] = struct{}{}
		if domainKey != "" {
			names[domainKey] = struct{}{}
		}
		if externalKey != "" {
			externalIDs[externalKey] = struct{}{}
		}

		tenants = append(tenants, Tenant{
			ExternalID: optional(externalID),
			Name:       e.Name,
			DomainName: optional(domainName),
			Namespace:  optional(normalize(e.Namespace)),
			Status:     StatusActive,
		})
	}

	return tenants
}

// normalize reads an optional string value, treating an empty one as absent.
func normalize(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// optional turns an empty value back into an absent one, so an empty string in the file is served as null.
func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// externalIDKey is the lookup key of an external id: the canonical form of a UUID, or the value itself when it is not a
// UUID. A UUID key is canonical because the by-id endpoint parses its argument into a UUID before looking it up.
func externalIDKey(externalID string) string {
	if parsed, err := uuid.Parse(externalID); err == nil {
		return parsed.String()
	}
	return strings.ToLower(externalID)
}
