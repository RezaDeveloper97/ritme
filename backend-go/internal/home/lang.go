package home

import (
	"embed"

	"github.com/ritme/backend-go/internal/i18n/lang"
)

// Section copy the web app shows (the articles heading and its link) is data: lang/<code>/home_sections.json, edited
// by the admin under Languages → Translations → server texts.
//
//go:embed lang/*/*.json
var langFS embed.FS

var sectionLang = lang.Package(langFS, "lang")
