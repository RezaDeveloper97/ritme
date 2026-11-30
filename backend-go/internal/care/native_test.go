package care

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidDeviceToken(t *testing.T) {
	assert.True(t, ValidDeviceToken(strings.Repeat("0a", 32)))
	for _, bad := range []string{"", strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("A", 64), strings.Repeat("g", 64), strings.Repeat("a", 63) + " "} {
		assert.False(t, ValidDeviceToken(bad), bad)
	}
}
