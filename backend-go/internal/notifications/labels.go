package notifications

import (
	"embed"

	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// The notifications copy (controller messages, validation attribute names, the neutral push line) is data:
// lang/<code>/notifications.json, one file per language, read through the platform translator. A language
// without the file (or a key) falls back to English (lang.FallbackLocale).
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = lang.Package(langFS, "lang")

// T is the notifications line for key ("push.neutral_title") in locale.
func T(key, locale string) string { return translator().Trans("notifications."+key, nil, locale) }

// attributes are the validation attribute names for locale, as flat "key", "name" pairs.
func attributes(locale string) []string {
	line, ok := translator().Get("notifications.attributes", locale)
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

// Tp is T with :placeholders replaced from params.
func Tp(key string, params map[string]string, locale string) string {
	return translator().Trans("notifications."+key, params, locale)
}
