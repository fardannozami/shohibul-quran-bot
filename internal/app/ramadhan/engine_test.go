package ramadhan

import (
	"strings"
	"testing"
	"time"
)

var start = time.Date(2027, 2, 8, 0, 0, 0, 0, time.Local)

func at(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 7, 0, 0, 0, time.Local) }

func TestCountdownLine(t *testing.T) {
	tests := []struct {
		name string
		now  time.Time
		want string
	}{
		{"far away", at(2026, 10, 1), ""},
		{"countdown", at(2026, 11, 16), "84 hari lagi"},
		{"tomorrow", at(2027, 2, 7), "besok"},
		{"first day", at(2027, 2, 8), "hari pertama"},
		{"day 10", at(2027, 2, 17), "hari ke-10"},
		{"day 30", at(2027, 3, 9), "hari ke-30"},
		{"after", at(2027, 3, 10), ""},
	}
	for _, tt := range tests {
		got := CountdownLine(start, tt.now)
		if tt.want == "" && got != "" {
			t.Errorf("%s: want empty, got %q", tt.name, got)
		}
		if tt.want != "" && !strings.Contains(got, tt.want) {
			t.Errorf("%s: want %q in %q", tt.name, tt.want, got)
		}
	}
}

func TestDaysUntil(t *testing.T) {
	if got := DaysUntil(start, at(2026, 11, 29)); got != 71 {
		t.Errorf("want 71, got %d", got)
	}
	if got := DaysUntil(start, at(2027, 2, 10)); got != -2 {
		t.Errorf("want -2, got %d", got)
	}
}

func TestWarmup(t *testing.T) {
	if got := WarmupStart(start, 30); !got.Equal(time.Date(2027, 1, 9, 0, 0, 0, 0, time.Local)) {
		t.Errorf("unexpected warmup start %v", got)
	}
	tests := []struct {
		now     time.Time
		in      bool
		elapsed int
	}{
		{at(2027, 1, 8), false, 0},
		{at(2027, 1, 9), true, 1},
		{at(2027, 2, 7), true, 30},
		{at(2027, 2, 8), false, 30},
	}
	for _, tt := range tests {
		if got := InWarmup(start, tt.now, 30); got != tt.in {
			t.Errorf("InWarmup(%v) = %v, want %v", tt.now, got, tt.in)
		}
		if got := WarmupElapsed(start, tt.now, 30); got != tt.elapsed {
			t.Errorf("WarmupElapsed(%v) = %d, want %d", tt.now, got, tt.elapsed)
		}
	}
	if got := BadgeMinActiveDays(30); got != 24 {
		t.Errorf("BadgeMinActiveDays(30) = %d, want 24", got)
	}
}

func TestWarmupDaysEnv(t *testing.T) {
	t.Setenv("RAMADHAN_WARMUP_DAYS", "40")
	if got := WarmupDays(); got != 40 {
		t.Errorf("want 40, got %d", got)
	}
	t.Setenv("RAMADHAN_WARMUP_DAYS", "abc")
	if got := WarmupDays(); got != DefaultWarmupDays {
		t.Errorf("want default, got %d", got)
	}
}

func TestTipOfDayRotates(t *testing.T) {
	day := at(2026, 11, 29)
	seen := map[string]bool{}
	for i := 0; i < len(Tips); i++ {
		seen[TipOfDay(day.AddDate(0, 0, i))] = true
	}
	if len(seen) != len(Tips) {
		t.Errorf("expected %d distinct tips over %d days, got %d", len(Tips), len(Tips), len(seen))
	}
	if TipOfDay(day) != TipOfDay(day.Add(10*time.Hour)) {
		t.Error("tip should be stable within a day")
	}
}

func TestMilestoneMessage(t *testing.T) {
	for _, d := range []int{60, 30, 10, 1} {
		if MilestoneMessage(d) == "" {
			t.Errorf("expected milestone for H-%d", d)
		}
	}
	for _, d := range []int{0, 2, 29, 59, 61, 100} {
		if MilestoneMessage(d) != "" {
			t.Errorf("unexpected milestone for H-%d", d)
		}
	}
}

func TestChecklistMessage(t *testing.T) {
	msg := ChecklistMessage(start, at(2026, 11, 29))
	if !strings.Contains(msg, "71 hari lagi") || !strings.Contains(msg, "16. ") {
		t.Errorf("unexpected checklist: %s", msg)
	}
}
