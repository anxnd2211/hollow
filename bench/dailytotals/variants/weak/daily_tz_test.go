package reports

import (
	"testing"
	"time"
)

func TestDailyTotalsLateEvening(t *testing.T) {
	est := time.FixedZone("EST", -5*60*60)
	got := DailyTotals([]Order{{At: time.Date(2024, 3, 9, 23, 30, 0, 0, est), Cents: 1500}}, est)
	if got[0].Day != "2024-03-09" {
		t.Errorf("Day = %s, want 2024-03-09", got[0].Day)
	}
}
