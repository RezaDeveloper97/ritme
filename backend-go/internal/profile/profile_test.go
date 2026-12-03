package profile

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
	"github.com/ritme/backend-go/internal/profile/model"
)

type fakeContent map[string]any

func (f fakeContent) Payload(_ context.Context, group, key, locale string) (any, bool, error) {
	v, ok := f[group+"|"+key+"|"+locale]
	return v, ok, nil
}

func profileWith(weight string, height int16) *model.UserProfile {
	return &model.UserProfile{
		Weight: sql.NullString{String: weight, Valid: weight != ""},
		Height: sql.NullInt16{Int16: height, Valid: height != 0},
	}
}

func TestBmi(t *testing.T) {
	assert.Equal(t, enums.BmiCategoryUnderweight, BmiCategoryOf(18.49))
	assert.Equal(t, enums.BmiCategoryNormal, BmiCategoryOf(18.5))
	assert.Equal(t, enums.BmiCategoryOverweight, BmiCategoryOf(25.0))
	assert.Equal(t, enums.BmiCategoryObese, BmiCategoryOf(30.0))

	msg := phpval.NewMap()
	msg.Set("message", "edited")
	b := Bmi{Content: fakeContent{"bmi_message|normal|en": msg, "bmi_message|normal|fa": "not-a-map"}}

	got, err := b.ForProfile(context.Background(), profileWith("58.50", 162), "en", "fa")
	require.NoError(t, err)
	out, err := jsonx.Marshal(got, jsonx.UnescapedUnicode)
	require.NoError(t, err)
	assert.JSONEq(t, `{"value":22.3,"category":"normal","category_label":"Normal","message":"edited"}`, string(out))

	got, err = b.ForProfile(context.Background(), profileWith("58.50", 162), "fa", "fa")
	require.NoError(t, err)
	m, _ := got.(*jsonx.OrderedMap).Get("message")
	assert.Equal(t, bmiDefaults[enums.BmiCategoryNormal]["fa"], m, "a non-map payload falls back")

	got, err = b.ForProfile(context.Background(), profileWith("58.50", 162), "ar", "fa")
	require.NoError(t, err)
	m, _ = got.(*jsonx.OrderedMap).Get("message")
	assert.Equal(t, bmiDefaults[enums.BmiCategoryNormal]["fa"], m, "unknown locale → default language text")

	got, err = b.ForProfile(context.Background(), profileWith("", 162), "fa", "fa")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestAttributeDirty(t *testing.T) {
	now := time.Date(2026, 9, 23, 10, 0, 0, 0, civildate.Tehran)
	assert.False(t, attributeDirty("60.50", "60.5", model.CastFloat, now))
	assert.True(t, attributeDirty("60.50", 61.0, model.CastFloat, now))
	assert.False(t, attributeDirty(int64(165), "165", model.CastInteger, now))
	assert.False(t, attributeDirty("2026-09-10", "2026-09-10", model.CastDateYMD, now))
	assert.True(t, attributeDirty("2026-09-10", "2026-09-11", model.CastDateYMD, now))
	assert.True(t, attributeDirty("non_ttc", nil, "", now))
	assert.False(t, attributeDirty(`["pcos"]`, []any{"pcos"}, model.CastArray, now))
	assert.True(t, attributeDirty(nil, []any{}, model.CastArray, now))
	assert.False(t, attributeDirty("Sara", "Sara", "", now))
	assert.True(t, attributeDirty(nil, "Sara", "", now))

	// BE08-9: a relative date resolves against the request clock, not the wall clock.
	assert.False(t, attributeDirty("2026-09-22", "yesterday", model.CastDateYMD, now))
	assert.True(t, attributeDirty("2026-09-23", "yesterday", model.CastDateYMD, now))
	assert.False(t, attributeDirty("2026-09-24", "tomorrow", model.CastDateYMD, now))
}

// BE08-8: the DELETE /account message is per-locale data with the English fallback, the strings unchanged.
func TestAccountDeletedMessage(t *testing.T) {
	assert.Equal(t, "Your account and all associated data have been deleted", PT("messages.account_deleted", "en"))
	assert.Equal(t, "حساب کاربری و همه داده\u200cهای شما حذف شد", PT("messages.account_deleted", "fa"))
	assert.Equal(t, PT("messages.account_deleted", "en"), PT("messages.account_deleted", "ar"), "a language without the line falls back to English")
}

func TestCycleFieldsChanged(t *testing.T) {
	p := &model.UserProfile{PeriodDuration: sql.NullInt16{Int16: 5, Valid: true}}
	assert.False(t, cycleFieldsChanged(p, map[string]any{"period_duration": "5", "weight": 70}))
	assert.True(t, cycleFieldsChanged(p, map[string]any{"period_duration": int64(6)}))
	assert.False(t, cycleFieldsChanged(p, map[string]any{"birthday": nil}))
	assert.True(t, cycleFieldsChanged(nil, map[string]any{"last_period_start": "2026-09-23"}))
}

func TestNameChangedNotice(t *testing.T) {
	got := NameChangedNotice(7, nil, `<b>"Sara" & 'co'</b>`)
	assert.Equal(t, "✏️ <b>تغییر نام کاربر</b>\nشناسه: <code>7</code>\nقبلی: —\n"+
		"جدید: &lt;b&gt;&quot;Sara&quot; &amp; &#039;co&#039;&lt;/b&gt;", got)
}

// D-22: the fa fallback copy names the app «ریتمی»; en keeps "Ritme".
func TestBmiDefaults_BrandPerLocale(t *testing.T) {
	for cat, byLocale := range bmiDefaults {
		assert.NotContains(t, byLocale["fa"], "Ritme", cat)
	}
	assert.Contains(t, bmiDefaults[enums.BmiCategoryNormal]["fa"], "ریتمی تلاش")
	assert.Contains(t, bmiDefaults[enums.BmiCategoryObese]["fa"], "در ریتمی سعی")
	assert.Contains(t, bmiDefaults[enums.BmiCategoryNormal]["en"], "Ritme aims")
	assert.Contains(t, bmiDefaults[enums.BmiCategoryObese]["en"], "At Ritme")
}
