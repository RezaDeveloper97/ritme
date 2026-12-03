package engine

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMedianOf(t *testing.T) {
	assert.Nil(t, MedianOf(nil))
	assert.Nil(t, MedianOf([]int{}))

	for _, tc := range []struct {
		in   []int
		want int
	}{
		{[]int{30}, 30},
		{[]int{31, 28, 29}, 29},
		{[]int{29, 28}, 29}, // §2.9: 28.5 → 29 (half up)
		{[]int{27, 28}, 28},
		{[]int{28, 30}, 29},
		{[]int{35, 26, 28, 30}, 29},
	} {
		in := append([]int(nil), tc.in...)
		got := MedianOf(in)
		require.NotNil(t, got)
		assert.Equal(t, tc.want, *got, "%v", tc.in)
		assert.Equal(t, tc.in, in, "the caller's slice is not reordered")
	}
}
