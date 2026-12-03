package view

import (
	"slices"

	"github.com/ritme/backend-go/internal/enums"
)

// HasFlag reports whether the read-time data-quality flag is set (test-only helper).
func (s OpenPeriodState) HasFlag(flag enums.DataQualityFlag) bool {
	return slices.Contains(s.DataQualityFlags, string(flag))
}
