// Package services holds the registry of services the agent can run.
package services

import (
	"fmt"
	"sort"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"gorm.io/gorm"
)

// Service is a unit of work run by the agent.
type Service interface {
	// Init registers endpoints and prepares storage.
	Init() error
	// Start begins work, e.g. launching autostart programs.
	Start() error
	// Stop ends work and releases resources.
	Stop() error
}

// Deps are the shared resources handed to every service.
type Deps struct {
	// Node is this server's node name, used in its NATS subjects.
	Node string
	Conn *nats.Conn
	DB   *gorm.DB
	// Dir is the service's own data directory.
	Dir string
	// Metrics is where the service registers its Prometheus metrics.
	Metrics prometheus.Registerer
	// Decode decodes the service's config block into v (a struct with hcl
	// tags). Attributes v does not declare are errors.
	Decode func(v any) error
}

// Creator builds a service from its dependencies.
type Creator func(Deps) (Service, error)

var registry = map[string]Creator{}

// Add registers a service under name. It is meant to be called from init.
func Add(name string, creator Creator) {
	if _, dup := registry[name]; dup {
		panic("services: duplicate service " + name)
	}
	registry[name] = creator
}

// Get returns the creator registered under name.
func Get(name string) (Creator, error) {
	if c, ok := registry[name]; ok {
		return c, nil
	}
	return nil, fmt.Errorf("unknown service %q (available: %v)", name, Names())
}

// Names lists the registered services.
func Names() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
