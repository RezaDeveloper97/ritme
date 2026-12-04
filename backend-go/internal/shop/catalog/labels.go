package catalog

import (
	"embed"

	"github.com/ritme/backend-go/internal/i18n/lang"
)

// The catalog's server copy (only the teen 403 today) is data: lang/<code>/shop_catalog.json, one file per language,
// read through the platform translator. A language without the file (or key) falls back to English.
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = lang.Package(langFS, "lang")

// T is the catalog line for key ("errors.teen_commercial_blocked") in locale.
func T(key, locale string) string { return translator().Trans("shop_catalog."+key, nil, locale) }
