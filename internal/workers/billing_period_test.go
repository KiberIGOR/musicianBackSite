package workers

import (
	"testing"
	"time"
)

func TestDuePeriodsUsesLocalZoneWhenLocationIsNil(t *testing.T) {
	created := time.Date(2026, 1, 15, 18, 0, 0, 0, time.UTC)
	now := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
	got := duePeriods(created, now, nil)
	want := duePeriods(created, now, time.Local)
	if len(got) != len(want) {
		t.Fatalf("nil location produced %d periods, local zone produced %d", len(got), len(want))
	}
	for i := range got {
		if billingPeriodKey(got[i]) != billingPeriodKey(want[i]) {
			t.Fatalf("period %d = %s, local = %s", i, billingPeriodKey(got[i]), billingPeriodKey(want[i]))
		}
	}
}

func TestOpenBillingPeriods(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)
	created := time.Date(2026, 1, 31, 12, 0, 0, 0, loc)
	now := time.Date(2026, 5, 2, 0, 0, 0, 0, loc)
	due := duePeriods(created, now, loc)

	keys := func(periods []time.Time) []string {
		out := make([]string, len(periods))
		for i, period := range periods {
			out[i] = billingPeriodKey(period)
		}
		return out
	}

	if got := keys(due); len(got) != 3 || got[0] != "2026-02-28" || got[1] != "2026-03-31" || got[2] != "2026-04-30" {
		t.Fatalf("due = %v", got)
	}

	firstRun := keys(openBillingPeriods(due, nil))
	if len(firstRun) != 1 || firstRun[0] != "2026-04-30" {
		t.Fatalf("first run = %v, want only the latest period", firstRun)
	}

	recorded := map[string]struct{}{"2026-02-28": {}}
	catchUp := keys(openBillingPeriods(due, recorded))
	if len(catchUp) != 2 || catchUp[0] != "2026-03-31" || catchUp[1] != "2026-04-30" {
		t.Fatalf("catch up = %v, want March and April", catchUp)
	}

	if openBillingPeriods(nil, nil) != nil {
		t.Fatal("empty due periods should stay empty")
	}
	if len(openBillingPeriods(due, map[string]struct{}{
		"2026-02-28": {},
		"2026-03-31": {},
		"2026-04-30": {},
	})) != 0 {
		t.Fatal("fully recorded periods should leave nothing open")
	}
}

func TestLatestDuePeriod(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)

	tests := []struct {
		name    string
		created time.Time
		now     time.Time
		want    string
		due     bool
	}{
		{
			name:    "before the first anniversary",
			created: time.Date(2026, 1, 15, 18, 0, 0, 0, loc),
			now:     time.Date(2026, 2, 14, 23, 0, 0, 0, loc),
			due:     false,
		},
		{
			name:    "on the first anniversary at midnight",
			created: time.Date(2026, 1, 15, 18, 0, 0, 0, loc),
			now:     time.Date(2026, 2, 15, 0, 0, 0, 0, loc),
			want:    "2026-02-15",
			due:     true,
		},
		{
			name:    "registration day itself is not a charge",
			created: time.Date(2026, 1, 15, 0, 30, 0, 0, loc),
			now:     time.Date(2026, 1, 15, 23, 0, 0, 0, loc),
			due:     false,
		},
		{
			name:    "january 31 clamps to february 28 and is not due the day before",
			created: time.Date(2026, 1, 31, 12, 0, 0, 0, loc),
			now:     time.Date(2026, 2, 27, 23, 0, 0, 0, loc),
			due:     false,
		},
		{
			name:    "january 31 is due on the last day of february",
			created: time.Date(2026, 1, 31, 12, 0, 0, 0, loc),
			now:     time.Date(2026, 2, 28, 0, 0, 0, 0, loc),
			want:    "2026-02-28",
			due:     true,
		},
		{
			name:    "day returns to 31 in march after a short february",
			created: time.Date(2026, 1, 31, 12, 0, 0, 0, loc),
			now:     time.Date(2026, 4, 10, 1, 0, 0, 0, loc),
			want:    "2026-03-31",
			due:     true,
		},
		{
			name:    "leap day uses february 28 in a non-leap year",
			created: time.Date(2024, 2, 29, 9, 0, 0, 0, loc),
			now:     time.Date(2025, 2, 28, 0, 0, 0, 0, loc),
			want:    "2025-02-28",
			due:     true,
		},
		{
			name:    "year boundary waits for the january anniversary",
			created: time.Date(2025, 12, 15, 10, 0, 0, 0, loc),
			now:     time.Date(2026, 1, 14, 23, 0, 0, 0, loc),
			due:     false,
		},
		{
			name:    "year boundary charges on the january anniversary",
			created: time.Date(2025, 12, 15, 10, 0, 0, 0, loc),
			now:     time.Date(2026, 1, 15, 8, 0, 0, 0, loc),
			want:    "2026-01-15",
			due:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := latestDuePeriod(tt.created, tt.now, loc)
			if ok != tt.due {
				t.Fatalf("due = %v, want %v", ok, tt.due)
			}
			if !tt.due {
				return
			}
			if key := billingPeriodKey(got); key != tt.want {
				t.Fatalf("period = %s, want %s", key, tt.want)
			}
		})
	}
}
