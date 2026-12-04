package messages

import (
	"embed"

	"github.com/ritme/backend-go/internal/i18n/lang"
)

// The API lines of the Go-only endpoints (/messages/feed, /selected, /events) are data: lang/<code>/feed.json; a
// language without the file (or a key) falls back to English (lang.FallbackLocale). /messages/daily keeps pick for
// Laravel byte-compat.
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = lang.Package(langFS, "lang")

// feedT is the line for key ("not_found") of the feed endpoints in locale.
func feedT(key, locale string) string { return translator().Trans("feed."+key, nil, locale) }
