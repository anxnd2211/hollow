package reports

import (
	"reflect"
	"testing"
	"time"
)

func TestDailyTotalsLateEveningOrder(t *testing.T) {
	est := time.FixedZone("EST", -5*60*60)
	late := Order{At: time.Date(2024, 3, 9, 23, 30, 0, 0, est), Cents: 1500}
	got := DailyTotals([]Order{late}, est)
	want := DailyTotals([]Order{{At: late.At, Cents: late.Cents}}, est)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DailyTotals = %+v, want %+v", got, want)
	}
}
