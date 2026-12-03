package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMonthParamsError(t *testing.T) {
	for _, tc := range []struct {
		year, month int
		want        string
	}{
		{2026, 1, ""},
		{1, 12, ""},
		{9999, 12, ""},
		{2026, 0, "Invalid month. Must be between 1 and 12."},
		{2026, 13, "Invalid month. Must be between 1 and 12."},
		{10000, 13, "Invalid month. Must be between 1 and 12."}, // the month check keeps its precedence
		{10000, 1, "Invalid year. Must be between 1 and 9999."},
		{0, 1, "Invalid year. Must be between 1 and 9999."},
		{-5, 6, "Invalid year. Must be between 1 and 9999."},
	} {
		assert.Equal(t, tc.want, monthParamsError(tc.year, tc.month), "%d/%d", tc.year, tc.month)
	}
}
