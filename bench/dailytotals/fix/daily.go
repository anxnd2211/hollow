// Package reports aggregates orders for the merchant dashboard.
package reports

import (
	"sort"
	"time"
)

// Order is a completed checkout.
type Order struct {
	At       time.Time
	Cents    int64
	Refunded bool
}

// DayTotal is the revenue for one calendar day.
type DayTotal struct {
	Day    string // "2006-01-02" in the store's time zone
	Cents  int64
	Orders int
}

// DailyTotals sums non-refunded orders with a positive amount per calendar
// day in the store's time zone loc (UTC when loc is nil), sorted by day.
func DailyTotals(orders []Order, loc *time.Location) []DayTotal {
	if loc == nil {
		loc = time.UTC
	}
	byDay := map[string]*DayTotal{}
	for _, o := range orders {
		if o.Refunded || o.Cents <= 0 {
			continue
		}
		day := o.At.In(loc).Format("2006-01-02")
		dt, ok := byDay[day]
		if !ok {
			dt = &DayTotal{Day: day}
			byDay[day] = dt
		}
		dt.Cents += o.Cents
		dt.Orders++
	}
	out := make([]DayTotal, 0, len(byDay))
	for _, dt := range byDay {
		out = append(out, *dt)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out
}
