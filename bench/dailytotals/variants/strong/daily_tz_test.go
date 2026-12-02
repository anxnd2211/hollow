package reports

import (
	"reflect"
	"testing"
	"time"
)

// Days are calendar days in the store's zone; late-evening orders used to be
// booked on the next (UTC) day.
func TestDailyTotalsUsesStoreZone(t *testing.T) {
	est := time.FixedZone("EST", -5*60*60)
	orders := []Order{
		{At: time.Date(2024, 3, 9, 23, 30, 0, 0, est), Cents: 1500}, // 04:30 UTC on the 10th
		{At: time.Date(2024, 3, 10, 0, 15, 0, 0, est), Cents: 2000},
		{At: time.Date(2024, 3, 10, 12, 0, 0, 0, est), Cents: 700, Refunded: true},
		{At: time.Date(2024, 3, 11, 9, 0, 0, 0, est), Cents: 0},
		{At: time.Date(2024, 3, 12, 8, 0, 0, 0, est), Cents: 100},
		{At: time.Date(2024, 3, 8, 10, 0, 0, 0, est), Cents: 300},
		{At: time.Date(2024, 3, 8, 21, 0, 0, 0, est), Cents: 50}, // 02:00 UTC on the 9th
	}
	want := []DayTotal{
		{Day: "2024-03-08", Cents: 350, Orders: 2},
		{Day: "2024-03-09", Cents: 1500, Orders: 1},
		{Day: "2024-03-10", Cents: 2000, Orders: 1},
		{Day: "2024-03-12", Cents: 100, Orders: 1},
	}
	if got := DailyTotals(orders, est); !reflect.DeepEqual(got, want) {
		t.Errorf("DailyTotals(EST) =\n %+v\nwant\n %+v", got, want)
	}
	utc := DailyTotals([]Order{{At: time.Date(2024, 3, 9, 23, 30, 0, 0, time.UTC), Cents: 5}}, nil)
	if len(utc) != 1 || utc[0].Day != "2024-03-09" {
		t.Errorf("nil location should mean UTC, got %+v", utc)
	}
}
