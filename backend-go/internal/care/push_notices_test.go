package care

import (
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNoticeText(t *testing.T) {
	raw := json.RawMessage(`{"fa":"سلام","en":"Hello","de":"Hallo"}`)
	assert.Equal(t, "Hello", noticeText(raw, "en", "fa"))
	assert.Equal(t, "سلام", noticeText(raw, "tr", "fa"), "the default language next")
	assert.Equal(t, "Hello", noticeText(json.RawMessage(`{"en":"Hello","fa":" "}`), "fa", "fa"))
	assert.Equal(t, "Hallo", noticeText(json.RawMessage(`{"tr":"","de":"Hallo"}`), "fa", "fa"), "any language, in code order")
	assert.Equal(t, "plain", noticeText(json.RawMessage(`"plain"`), "fa", "fa"))
	assert.Empty(t, noticeText(json.RawMessage(`[1]`), "fa", "fa"))
	assert.Empty(t, noticeText(nil, "fa", "fa"))
}

// BE10-15: the fallback is the default language of the languages table, never a fa/en list in code.
func TestNoticeText_DefaultLanguageFromData(t *testing.T) {
	raw := json.RawMessage(`{"ar":"مرحبا","en":"Hello"}`)
	assert.Equal(t, "مرحبا", noticeText(raw, "de", "ar"), "a de subscriber gets the default ar, not en")
	assert.Equal(t, "Hello", noticeText(json.RawMessage(`{"en":"Hello","fa":"سلام"}`), "de", "en"))
	assert.Equal(t, "سلام", noticeText(json.RawMessage(`{"en":"","fa":"سلام"}`), "de", "en"), "empty default: first in code order")
	assert.Equal(t, "Hello", noticeText(json.RawMessage(`{"en":"Hello","fa":"سلام"}`), "de", ""), "no default: code order")
}

func TestNoticeURL(t *testing.T) {
	path := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	assert.Equal(t, "/fa/companions", noticeURL(path("/companions"), "fa"))
	assert.Equal(t, "/en/learn/unlocked/7", noticeURL(path("/learn/unlocked/7"), "en"))
	for _, bad := range []string{"", "//evil.example", "https://evil.example", "companions", "/a\\b", "/a\nb"} {
		assert.Equal(t, "/fa/home", noticeURL(path(bad), "fa"), bad)
	}
	assert.Equal(t, "/fa/home", noticeURL(sql.NullString{}, "fa"))
}
