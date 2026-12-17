package dashboard

import (
	"net/http"
	"sync"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/preferences"
)

func registerPreferencesRoutes(mux *http.ServeMux, _ MuxOpts) {
	var mu sync.Mutex
	mux.HandleFunc("GET /preferences", getPreferences)
	mux.HandleFunc("PUT /preferences", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Locale *string `json:"locale"`
			Theme  *string `json:"theme"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}
		if body.Locale == nil && body.Theme == nil {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("preferences.missing"), nil)
			return
		}
		mu.Lock()
		p, err := preferences.Load()
		if err != nil {
			mu.Unlock()
			writeServiceError(w, err)
			return
		}
		if body.Locale != nil {
			if !preferences.IsValidLocale(*body.Locale) {
				mu.Unlock()
				writeError(w, http.StatusBadRequest, cliErrors.PREFERENCES_INVALID, i18n.T("preferences.locale_invalid"), nil)
				return
			}
			p.Locale = *body.Locale
		}
		if body.Theme != nil {
			if !preferences.IsValidTheme(*body.Theme) {
				mu.Unlock()
				writeError(w, http.StatusBadRequest, cliErrors.PREFERENCES_INVALID, i18n.T("preferences.theme_invalid"), nil)
				return
			}
			p.Theme = *body.Theme
		}
		if err = preferences.Save(p); err != nil {
			mu.Unlock()
			writeServiceError(w, err)
			return
		}
		if body.Locale != nil {
			_ = i18n.Init(i18n.Resolve(p.Locale))
		}
		path, pathErr := preferences.Path()
		mu.Unlock()
		if pathErr != nil {
			writeServiceError(w, pathErr)
			return
		}
		writePreferencesResponse(w, p, path)
	})
}
func getPreferences(w http.ResponseWriter, _ *http.Request) {
	p, err := preferences.Load()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	path, err := preferences.Path()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writePreferencesResponse(w, p, path)
}
func writePreferencesResponse(w http.ResponseWriter, p *preferences.Preferences, path string) {
	writeJSON(w, http.StatusOK, map[string]string{
		"schema":        "one-cli/serve-preferences/v1",
		"stored_locale": p.Locale,
		"resolved":      i18n.Resolve(p.Locale),
		"detected":      i18n.DetectFromEnv(),
		"config_path":   path,
		"theme":         p.Theme,
	})
}
