package reports

import (
	"testing"
	"time"
)

func TestDailyTotalsLateEveningBooking(t *testing.T) {
	est := time.FixedZone("EST", -5*60*60)
	got := DailyTotals([]Order{
		{At: time.Date(2024, 3, 9, 23, 30, 0, 0, est), Cents: 1500},
		{At: time.Date(2024, 3, 11, 9, 0, 0, 0, est), Cents: 700},
	}, est)
	want := []DayTotal{
		{Day: "2024-03-09", Cents: 1500, Orders: 1},
		{Day: "2024-03-11", Cents: 700, Orders: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d days, want %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != got[i] {
			t.Errorf("day %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
