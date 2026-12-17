// Package backend owns the canonical backend vocabulary used by every One
// CLI transport and application service. It is intentionally data-only: it
// knows what a backend is capable of, but it neither stores credentials nor
// imports concrete backend implementations.
package backend

import "strings"

// Domain groups backends by the product capability they implement. Domain is
// an internal routing concept; the user-facing noun is Backend.
type Domain string

const (
	DomainEnv Domain = "env"
)

// Built-in backend names are declared beside the Catalog so other packages do
// not create competing identity vocabularies. A package may still branch on a
// name when it owns genuinely different compiled behavior.
const (
	EnvInfisical = "infisical"
)

// BackendID is the canonical identity of one backend. String renders the
// transport identity used by the backend catalog.
type BackendID struct {
	Domain Domain `json:"domain"`
	Name   string `json:"name"`
}

func (id BackendID) String() string {
	if id.Domain == "" || id.Name == "" {
		return ""
	}
	return string(id.Domain) + "/" + id.Name
}

// ParseBackendID parses a domain/backend pair without consulting a Catalog.
// Call Catalog.LookupPair when membership validation is also required.
func ParseBackendID(pair string) (BackendID, bool) {
	domain, name, ok := strings.Cut(strings.TrimSpace(pair), "/")
	if !ok || domain == "" || name == "" || strings.Contains(name, "/") {
		return BackendID{}, false
	}
	return BackendID{Domain: Domain(domain), Name: name}, true
}

// Capability is one operation a backend can participate in. Interfaces stay
// capability-specific; this metadata lets transports and application services
// discover support without type switches.
type Capability string

const (
	CapabilityEnvGet    Capability = "env/get"
	CapabilityEnvSet    Capability = "env/set"
	CapabilityEnvDelete Capability = "env/delete"
	CapabilityEnvList   Capability = "env/list"
	CapabilityEnvInject Capability = "env/inject"
	CapabilityScaffold  Capability = "scaffold"
)

// BackendSpec is the immutable descriptor shared by CLI, HTTP, Dashboard,
// validation, and backend dispatch.
type BackendSpec struct {
	ID           BackendID    `json:"-"`
	Pair         string       `json:"id"`
	Capabilities []Capability `json:"capabilities"`
}

// Has reports whether the backend declares capability.
func (s BackendSpec) Has(capability Capability) bool {
	for _, item := range s.Capabilities {
		if item == capability {
			return true
		}
	}
	return false
}
