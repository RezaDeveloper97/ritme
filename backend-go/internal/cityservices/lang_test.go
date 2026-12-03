package cityservices

import (
	"encoding/json"
	"io/fs"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// BE11-15: the copy lives in lang/<code>/cityservices.json; every file has the same keys, and a language without a
// file (added in admin) gets the English lines instead of nothing.
func TestLang_FilesAndFallback(t *testing.T) {
	keys := func(code string) (msgs, attrs []string) {
		raw, err := fs.ReadFile(langFS, "lang/"+code+"/cityservices.json")
		require.NoError(t, err)
		var f struct{ Messages, Attributes map[string]string }
		require.NoError(t, json.Unmarshal(raw, &f))
		for k, v := range f.Messages {
			assert.NotEmpty(t, v, code+" "+k)
			msgs = append(msgs, k)
		}
		for k := range f.Attributes {
			attrs = append(attrs, k)
		}
		sort.Strings(msgs)
		sort.Strings(attrs)
		return msgs, attrs
	}
	enMsgs, enAttrs := keys("en")
	codes, err := fs.ReadDir(langFS, "lang")
	require.NoError(t, err)
	for _, d := range codes {
		m, a := keys(d.Name())
		assert.Equal(t, enMsgs, m, d.Name())
		assert.Equal(t, enAttrs, a, d.Name())
	}

	assert.Equal(t, "برای این زمان یک رزرو باز داری.", msg("slot_taken", "fa"))
	assert.Equal(t, "You already have an open booking for this time.", msg("slot_taken", "de"), "unknown language → English")
	assert.Equal(t, "cityservices.messages.nope", msg("nope", "fa"), "a missing key shows itself, never an empty message")

	fa, de := attributes("fa"), attributes("de")
	require.Len(t, fa, 2*len(enAttrs))
	assert.Equal(t, []string{"listing_id", "مرکز"}, fa[:2])
	assert.Equal(t, []string{"listing_id", "venue"}, de[:2], "unknown language → English names")
}
