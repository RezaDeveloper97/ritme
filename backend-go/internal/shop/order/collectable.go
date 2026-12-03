package order

import (
	"math/bits"
	"sort"
)

// ShipmentAmount is the money of one seller shipment of an order: its items and its shipping fee (toman).
type ShipmentAmount struct {
	ID          uint64
	ItemsTotal  uint64
	ShippingFee uint64
}

// Collectables is what to collect for each shipment of one COD order (BE04-1, user decision 2026-12-03): the order
// discount is split pro rata by each shipment's items_total (rounded down), the rounding remainder goes on the last
// shipment (highest id), and each shipment's collectable = items_total + shipping_fee − its share of the discount.
// The amounts sum exactly to the order's payable_total (items_total + shipping_total − discount_total). ships are
// all the shipments of the order; the result is keyed by shipment id.
func Collectables(discount uint64, ships []ShipmentAmount) map[uint64]uint64 {
	out := make(map[uint64]uint64, len(ships))
	if len(ships) == 0 {
		return out
	}
	sorted := append([]ShipmentAmount(nil), ships...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	var itemsTotal uint64
	for _, s := range sorted {
		itemsTotal += s.ItemsTotal
	}
	left := discount
	for i, s := range sorted {
		share := left // the last shipment takes what is left (the rounding remainder)
		if i < len(sorted)-1 {
			share = 0
			if itemsTotal > 0 {
				// discount × items / itemsTotal without overflowing: items ≤ itemsTotal, so the quotient fits.
				hi, lo := bits.Mul64(discount, s.ItemsTotal)
				share, _ = bits.Div64(hi, lo, itemsTotal)
			}
			share = min(share, left)
			left -= share
		}
		gross := s.ItemsTotal + s.ShippingFee
		if share > gross {
			share = gross // never a negative amount to collect
		}
		out[s.ID] = gross - share
	}
	return out
}
