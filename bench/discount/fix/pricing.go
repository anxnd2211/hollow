// Package pricing computes order line totals.
package pricing

// LineTotal returns the total in cents for qty units at unitCents each,
// after taking pct percent off. The discount is rounded to the nearest
// cent, with exact halves rounded up in the customer's favour. A pct above
// 100 is treated as 100, a pct at or below 0 as no discount, and qty <= 0
// yields 0.
func LineTotal(unitCents int64, qty int, pct int) int64 {
	if qty <= 0 {
		return 0
	}
	gross := unitCents * int64(qty)
	if pct <= 0 {
		return gross
	}
	if pct > 100 {
		pct = 100
	}
	discount := roundHalfUp(gross*int64(pct), 100)
	return gross - discount
}

// roundHalfUp divides n by d, rounding exact halves up. n must be >= 0 and
// d > 0.
func roundHalfUp(n, d int64) int64 {
	return (n + d/2) / d
}
