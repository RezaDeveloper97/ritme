package messages

import (
	"encoding/json"
	"io/fs"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// BE02-16: the feed/event API lines come from the language files, not from a hard-coded fa/en pair; a language
// without them falls back to English.
func TestFeedT_FromLanguageFiles(t *testing.T) {
	assert.Equal(t, "پیام پیدا نشد", feedT("not_found", "fa"))
	assert.Equal(t, "Message not found.", feedT("not_found", "en"))
	assert.Equal(t, "Message not found.", feedT("not_found", "ar"), "fallback language")
	assert.Equal(t, "The slot is invalid.", feedT("slot_invalid", "de"))
}

// Every language file carries the same keys, none empty.
func TestFeedLang_SameKeysEverywhere(t *testing.T) {
	files, err := fs.Glob(langFS, "lang/*/feed.json")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(files), 2)
	var want []string
	for _, f := range files {
		raw, err := langFS.ReadFile(f)
		require.NoError(t, err)
		var m map[string]string
		require.NoError(t, json.Unmarshal(raw, &m), f)
		keys := slices.Sorted(maps.Keys(m))
		if want == nil {
			want = keys
		}
		assert.Equal(t, want, keys, f)
		for k, v := range m {
			assert.NotEmpty(t, v, "%s %s", f, k)
		}
	}
}
