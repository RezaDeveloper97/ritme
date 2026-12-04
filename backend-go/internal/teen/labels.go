package teen

import (
	"embed"

	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// The teen controller copy (messages, validation lines, attribute names) is data: lang/<code>/teen.json, read through
// the platform translator; a language without the file (or key) falls back to English. Health copy (signs, FAQ, kit)
// is catalog content, not here.
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = lang.Package(langFS, "lang")

// T is the teen line for key ("messages.profile_saved") in locale.
func T(key, locale string) string { return translator().Trans("teen."+key, nil, locale) }

// attributes are the validation attribute names for locale, as flat "key", "name" pairs.
func attributes(locale string) []string {
	line, ok := translator().Get("teen.attributes", locale)
	m, isMap := line.(phpval.Map)
	if !ok || !isMap {
		return nil
	}
	var kv []string
	for _, k := range m.Keys() {
		if v, ok := m.Get(k); ok {
			if s, ok := v.(string); ok {
				kv = append(kv, k, s)
			}
		}
	}
	return kv
}
