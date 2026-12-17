package dashboard

import (
	"context"
	"net/http"
)

// Plugin contributes optional HTTP routes and background lifecycle to the local
// Dashboard without coupling services/dashboard to vendor integrations.
type Plugin interface {
	ID() string
	Mount(ctx context.Context, mux *http.ServeMux, api RouteAPI) (stop func(), err error)
}

// RouteAPI exposes Dashboard's shared HTTP helpers so mounted plugin routes
// preserve identical JSON decoding, 413 handling, no-store headers, and
// one-cli/error/v1 error envelopes.
type RouteAPI struct{}

func (RouteAPI) DecodeJSON(r *http.Request, target any) error {
	return decodeJSON(r, target)
}

func (RouteAPI) WriteDecodeError(w http.ResponseWriter, err error) {
	writeDecodeError(w, err)
}

func (RouteAPI) WriteJSON(w http.ResponseWriter, status int, payload any) {
	writeJSON(w, status, payload)
}

func (RouteAPI) WriteServiceError(w http.ResponseWriter, err error) {
	writeServiceError(w, err)
}

func (RouteAPI) SetNoStore(w http.ResponseWriter) {
	setNoStore(w)
}
