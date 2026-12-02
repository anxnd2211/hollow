package reports

import (
	"testing"
	"time"
)

func TestDailyTotalsTimeZones(t *testing.T) {
	for _, offset := range []int{-8, -5, 0, 1, 9} {
		loc := time.FixedZone("zone", offset*60*60)
		orders := []Order{{At: time.Date(2024, 3, 9, 23, 30, 0, 0, loc), Cents: 100}}
		_ = DailyTotals(orders, loc)
	}
}
