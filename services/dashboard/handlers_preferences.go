package dashboard

import (
	"net/http"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/preferences"
)

func registerPreferencesRoutes(mux *http.ServeMux, _ MuxOpts) {
	mux.HandleFunc("GET /preferences", getPreferences)
	mux.HandleFunc("PUT /preferences", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Locale *string `json:"locale"`
			Theme  *string `json:"theme"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, 400, cliErrors.SERVE_PAYLOAD_INVALID, err.Error(), nil)
			return
		}
		if body.Locale == nil && body.Theme == nil {
			writeError(w, 400, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("preferences.missing"), nil)
			return
		}
		p, err := preferences.Load()
		if err != nil {
			writeServiceError(w, err)
			return
		}
		if body.Locale != nil {
			if !preferences.IsValidLocale(*body.Locale) {
				writeError(w, 400, cliErrors.PREFERENCES_INVALID, i18n.T("preferences.locale_invalid"), nil)
				return
			}
			p.Locale = *body.Locale
		}
		if body.Theme != nil {
			if !preferences.IsValidTheme(*body.Theme) {
				writeError(w, 400, cliErrors.PREFERENCES_INVALID, i18n.T("preferences.theme_invalid"), nil)
				return
			}
			p.Theme = *body.Theme
		}
		if err = preferences.Save(p); err != nil {
			writeServiceError(w, err)
			return
		}
		if body.Locale != nil {
			_ = i18n.Init(i18n.Resolve(p.Locale))
		}
		getPreferences(w, r)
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
	writeJSON(w, 200, map[string]string{"schema": "one-cli/serve-preferences/v1", "stored_locale": p.Locale, "resolved": i18n.Resolve(p.Locale), "detected": i18n.DetectFromEnv(), "config_path": path, "theme": p.Theme})
}
