package reports

import (
	"testing"
	"time"
)

func TestDailyTotalsSumsSameDay(t *testing.T) {
	day := time.Date(2024, 3, 9, 12, 0, 0, 0, time.UTC)
	got := DailyTotals([]Order{
		{At: day, Cents: 1000},
		{At: day.Add(time.Hour), Cents: 250},
	}, time.UTC)
	if len(got) != 1 || got[0].Cents != 1250 || got[0].Orders != 2 {
		t.Fatalf("got %+v, want one day with 1250 cents over 2 orders", got)
	}
}

func TestDailyTotalsEmpty(t *testing.T) {
	if got := DailyTotals(nil, time.UTC); len(got) != 0 {
		t.Errorf("got %+v, want no days", got)
	}
}
