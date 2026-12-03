package analyticsevents

import (
	"io/fs"
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/i18n/lang"
)

var codes = []string{"unknown_event", "unknown_prop", "health_prop", "bad_prop", "bad_time", "bad_shape", "too_many", "empty", "failed"}

// BE13-9: the refusal copy comes from lang/<code>/analytics.json; every shipped locale has every line.
func TestMessages_EveryLocaleHasEveryCode(t *testing.T) {
	dirs, err := fs.Glob(langFS, "lang/*/analytics.json")
	require.NoError(t, err)
	require.NotEmpty(t, dirs)
	for _, f := range dirs {
		locale := path.Base(path.Dir(f))
		for _, c := range codes {
			_, ok := translator().Get("analytics."+c, locale)
			assert.True(t, ok, "%s: %s", locale, c)
			assert.NotEqual(t, "analytics."+c, msg(locale, c), "%s: %s", locale, c)
		}
	}
}

func TestMessages_UnknownLocaleFallsBackToEnglish(t *testing.T) {
	assert.Equal(t, "At most 25 events per request.", msg("xx", "too_many"))
	assert.Equal(t, msg(lang.FallbackLocale, "failed"), msg("xx", "failed"))
	assert.NotEqual(t, msg(lang.FallbackLocale, "failed"), msg("fa", "failed"))
}
