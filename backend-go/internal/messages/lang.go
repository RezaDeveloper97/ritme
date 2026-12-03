package messages

import (
	"embed"
	"io/fs"
	"sync"

	"github.com/ritme/backend-go/internal/i18n/lang"
)

// The API lines of the Go-only endpoints (/messages/feed, /selected, /events) are data: lang/<code>/feed.json; a
// language without the file (or a key) falls back to English (lang.FallbackLocale). /messages/daily keeps pick for
// Laravel byte-compat.
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = sync.OnceValue(func() *lang.Translator {
	sub, err := fs.Sub(langFS, "lang")
	if err != nil {
		panic(err)
	}
	t, err := lang.New(sub, lang.FallbackLocale)
	if err != nil {
		panic(err) // embedded files are checked by the package tests
	}
	return t
})

// feedT is the line for key ("not_found") of the feed endpoints in locale.
func feedT(key, locale string) string { return translator().Trans("feed."+key, nil, locale) }
