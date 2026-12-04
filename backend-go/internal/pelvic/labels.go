package pelvic

import (
	"embed"

	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// The pelvic copy (controller messages, validation attribute names) is data: lang/<code>/pelvic.json, one file per
// language, read through the platform translator. A language without the file (or a key) falls back to English
// (lang.FallbackLocale). Level and alert copy is catalog content, not here.
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = lang.Package(langFS, "lang")

// T is the pelvic line for key ("messages.session_saved") in locale.
func T(key, locale string) string { return translator().Trans("pelvic."+key, nil, locale) }

// attributes are the validation attribute names for locale, as flat "key", "name" pairs.
func attributes(locale string) []string {
	line, ok := translator().Get("pelvic.attributes", locale)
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
