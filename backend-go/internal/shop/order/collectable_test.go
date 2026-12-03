package order

import (
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// BE04-1: two sellers, COD. A 800,000 + fee 50,000, B 300,000 + fee 40,000, discount 100,000 → order payable 1,090,000.
// The discount splits 800:300 → 72,727.27… / 27,272.72…: A takes the rounded-down 72,727, B (the last) the remainder
// 27,273. Each queue row shows its own amount and the two sum to the order's payable_total (not 2 × 1,090,000).
func TestCollectables_TwoSellersWithRounding(t *testing.T) {
	ships := []ShipmentAmount{{ID: 12, ItemsTotal: 300_000, ShippingFee: 40_000}, {ID: 11, ItemsTotal: 800_000, ShippingFee: 50_000}}
	got := Collectables(100_000, ships)
	assert.Equal(t, map[uint64]uint64{11: 777_273, 12: 312_727}, got)
	assert.EqualValues(t, 1_090_000, got[11]+got[12], "the shipments sum to the order payable_total")
}

func TestCollectables_EdgeCases(t *testing.T) {
	assert.Empty(t, Collectables(5_000, nil))
	assert.Equal(t, map[uint64]uint64{1: 95_000}, Collectables(10_000, []ShipmentAmount{{ID: 1, ItemsTotal: 80_000, ShippingFee: 25_000}}),
		"one shipment carries the whole discount")
	assert.Equal(t, map[uint64]uint64{1: 30_000, 2: 20_000}, Collectables(0, []ShipmentAmount{{1, 20_000, 10_000}, {2, 20_000, 0}}),
		"no discount: items + fee")
	// Three equal shipments, 100 off: 33 + 33 + 34 (the remainder on the last).
	got := Collectables(100, []ShipmentAmount{{1, 1_000, 0}, {2, 1_000, 0}, {3, 1_000, 0}})
	assert.Equal(t, map[uint64]uint64{1: 967, 2: 967, 3: 966}, got)
	// Huge amounts do not overflow (discount × items > 2^64).
	big := Collectables(1e12, []ShipmentAmount{{1, 3e12, 0}, {2, 1e12, 0}})
	assert.EqualValues(t, 3e12-75e10, big[1])
	assert.EqualValues(t, 1e12-25e10, big[2])
}

func TestCollectables_AlwaysSumToPayable(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // deterministic test data
	for range 2000 {
		n := 1 + r.IntN(5)
		ships := make([]ShipmentAmount, n)
		var items, fees uint64
		for i := range ships {
			ships[i] = ShipmentAmount{ID: uint64(100 - i), ItemsTotal: 1 + r.Uint64N(5_000_000), ShippingFee: r.Uint64N(90_000)} //nolint:gosec // small
			items += ships[i].ItemsTotal
			fees += ships[i].ShippingFee
		}
		discount := r.Uint64N(items + 1)
		got := Collectables(discount, ships)
		require.Len(t, got, n)
		var sum uint64
		for _, v := range got {
			sum += v
		}
		require.Equal(t, items+fees-discount, sum, "ships %+v discount %d", ships, discount)
	}
}
