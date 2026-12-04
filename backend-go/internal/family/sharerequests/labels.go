package sharerequests

import (
	"embed"

	"github.com/ritme/backend-go/internal/i18n/lang"
)

// The share-request copy is data: lang/<code>/share_requests.json (English fallback).
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = lang.Package(langFS, "lang")

// T is the share-request line for key in locale.
func T(key, locale string) string { return translator().Trans("share_requests."+key, nil, locale) }
