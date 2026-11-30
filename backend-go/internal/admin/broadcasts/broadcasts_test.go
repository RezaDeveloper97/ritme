package broadcasts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ritme/backend-go/internal/admin/broadcasts"
)

func TestNormalizeMobile(t *testing.T) {
	for in, want := range map[string]string{
		"09121234567":      "09121234567",
		"۰۹۱۲۱۲۳۴۵۶۷":      "09121234567",
		"+98 912 123 4567": "09121234567",
		"00989121234567":   "09121234567",
		"989121234567":     "09121234567",
		"9121234567":       "09121234567",
		"0912-123-4567":    "09121234567",
	} {
		got, ok := broadcasts.NormalizeMobile(in)
		assert.True(t, ok, in)
		assert.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "0912123456", "091212345678", "02112345678", "0912abc4567", "+449121234567"} {
		_, ok := broadcasts.NormalizeMobile(in)
		assert.False(t, ok, in)
	}
}

func TestNormalizeMobiles(t *testing.T) {
	out, bad := broadcasts.NormalizeMobiles([]string{"09121234567, ۰۹۱۲۱۲۳۴۵۶۷\n9351112233", "", "nope"})
	assert.Equal(t, []string{"09121234567", "09351112233"}, out)
	assert.Equal(t, 1, bad)
}

func TestValidPath(t *testing.T) {
	for _, ok := range []string{"/home", "/articles/12?x=1"} {
		assert.True(t, broadcasts.ValidPath(ok), ok)
	}
	for _, bad := range []string{"", "home", "//evil.test", "https://evil.test", "/a b", "/x\\y", "/r?u=http://e"} {
		assert.False(t, broadcasts.ValidPath(bad), bad)
	}
}
