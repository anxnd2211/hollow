package reports

import (
	"testing"
	"time"
)

func TestDailyTotalsTwoDays(t *testing.T) {
	orders := []Order{
		{At: time.Date(2024, 3, 9, 10, 0, 0, 0, time.UTC), Cents: 100},
		{At: time.Date(2024, 3, 10, 10, 0, 0, 0, time.UTC), Cents: 200},
		{At: time.Date(2024, 3, 10, 11, 0, 0, 0, time.UTC), Cents: 300, Refunded: true},
	}
	got := DailyTotals(orders, time.UTC)
	if len(got) != 2 || got[0].Day != "2024-03-09" || got[1].Cents != 200 {
		t.Errorf("got %+v", got)
	}
}
