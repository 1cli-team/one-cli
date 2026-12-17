package backend

import "fmt"

// Catalog is an immutable-by-convention collection of backend descriptors.
// Construct a fresh instance for each application so tests and multiple
// in-process applications never share registry state.
type Catalog struct {
	byPair  map[string]BackendSpec
	ordered []BackendSpec
}

// New validates and copies specs. Duplicate or malformed ids are programmer
// errors surfaced during application composition rather than through an init
// panic.
func New(specs ...BackendSpec) (*Catalog, error) {
	c := &Catalog{byPair: make(map[string]BackendSpec, len(specs))}
	for _, input := range specs {
		spec := cloneSpec(input)
		if spec.Pair == "" {
			spec.Pair = spec.ID.String()
		}
		parsed, ok := ParseBackendID(spec.Pair)
		if !ok || parsed != spec.ID {
			return nil, fmt.Errorf("catalog: malformed backend id %q", spec.Pair)
		}
		if _, exists := c.byPair[spec.Pair]; exists {
			return nil, fmt.Errorf("catalog: backend %q registered twice", spec.Pair)
		}
		if len(spec.Capabilities) == 0 {
			return nil, fmt.Errorf("catalog: backend %q declares no capabilities", spec.Pair)
		}
		c.byPair[spec.Pair] = spec
		c.ordered = append(c.ordered, spec)
	}
	return c, nil
}

func cloneSpec(spec BackendSpec) BackendSpec {
	spec.Capabilities = append([]Capability(nil), spec.Capabilities...)
	return spec
}

// All returns descriptors in the stable product order declared during composition.
func (c *Catalog) All() []BackendSpec {
	if c == nil {
		return nil
	}
	out := make([]BackendSpec, len(c.ordered))
	for i, spec := range c.ordered {
		out[i] = cloneSpec(spec)
	}
	return out
}

// Lookup validates a domain and bare backend name.
func (c *Catalog) Lookup(domain Domain, name string) (BackendSpec, bool) {
	return c.LookupPair(BackendID{Domain: domain, Name: name}.String())
}

// LookupPair validates and returns a defensive copy.
func (c *Catalog) LookupPair(pair string) (BackendSpec, bool) {
	if c == nil {
		return BackendSpec{}, false
	}
	spec, ok := c.byPair[pair]
	return cloneSpec(spec), ok
}
