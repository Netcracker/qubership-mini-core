package service

import (
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes"
)

// Repository supplies the route configuration. The file-backed implementation lives in repository.
type Repository interface {
	Load() (routes.Routes, error)
}

// Entry is one service in a tenant's services list.
type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// TenantData is the route-derived part of a tenant representation.
type TenantData struct {
	Services []Entry
	Routes   []string
}

// Service holds the route rules and the default URL scheme. It does not know about HTTP.
type Service struct {
	repository      Repository
	defaultProtocol string
}

func New(repository Repository, defaultProtocol string) *Service {
	return &Service{repository: repository, defaultProtocol: defaultProtocol}
}

func (s *Service) View(tenantID, protocol string, includeRoutes bool) (TenantData, error) {
	allRoutes, err := s.load()
	if err != nil {
		return TenantData{}, err
	}

	data := TenantData{
		Services: entries(allRoutes.For(tenantID), s.protocol(protocol)),
		Routes:   []string{},
	}
	if includeRoutes {
		data.Routes = allRoutes.TrustedHostsWithCommon(tenantID)
	}
	return data, nil
}

func (s *Service) load() (routes.Routes, error) {
	return s.repository.Load()
}

func (s *Service) protocol(requested string) string {
	if requested != "" {
		return requested
	}
	return s.defaultProtocol
}

func entries(tenantRoutes []routes.Route, protocol string) []Entry {
	services := make([]Entry, 0, len(tenantRoutes))
	for _, route := range tenantRoutes {
		services = append(services, Entry{ID: route.ID, Name: route.Name, URL: route.URL(protocol)})
	}
	return services
}
