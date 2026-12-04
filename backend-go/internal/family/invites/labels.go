package invites

import (
	"embed"

	"github.com/ritme/backend-go/internal/i18n/lang"
)

// The invite copy (controller messages, validation lines, owner notices) is data: lang/<code>/invites.json, read
// through the platform translator; a language without the file (or key) falls back to English.
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = lang.Package(langFS, "lang")

// T is the invite line for key ("messages.not_found") in locale, with Laravel-style :name replacements.
func T(key, locale string, params ...string) string {
	var p map[string]string
	if len(params) > 1 {
		p = make(map[string]string, len(params)/2)
		for i := 0; i+1 < len(params); i += 2 {
			p[params[i]] = params[i+1]
		}
	}
	return translator().Trans("invites."+key, p, locale)
}
