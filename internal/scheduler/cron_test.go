package scheduler

import (
	"strings"
	"testing"
	"time"

	"github.com/fardannozami/shohibul-quran-bot/internal/app/kajian"
	"github.com/fardannozami/shohibul-quran-bot/internal/app/motivation"
	"github.com/fardannozami/shohibul-quran-bot/internal/app/prayer"
)

func TestBuildMorningDigestRamadhan(t *testing.T) {
	t.Setenv("RAMADHAN_DATE", "2027-02-08")
	t.Setenv("RAMADHAN_WARMUP_DAYS", "30")
	s := &CronService{motEngine: motivation.NewEngine(), prayerEngine: prayer.NewEngine(), kajianEngine: kajian.NewEngine()}
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 7, 0, 0, 0, time.Local) }

	tests := []struct {
		name    string
		now     time.Time
		want    []string
		notWant []string
	}{
		{"far away", at(2026, 10, 1), nil, []string{"Persiapan Ramadhan", "MENUJU RAMADHAN"}},
		{"regular day", at(2026, 11, 29), []string{"71 hari lagi", "Persiapan Ramadhan"}, []string{"MENUJU RAMADHAN"}},
		{"H-60", at(2026, 12, 10), []string{"H-60 MENUJU RAMADHAN", "Persiapan Ramadhan"}, []string{"hari lagi*"}},
		{"H-30 + warmup", at(2027, 1, 9), []string{"H-30 MENUJU RAMADHAN", "TANTANGAN PEMANASAN"}, nil},
		{"H-1", at(2027, 2, 7), []string{"BESOK RAMADHAN"}, nil},
		{"first day", at(2027, 2, 8), []string{"Ramadhan Mubarak"}, []string{"Persiapan Ramadhan"}},
	}
	for _, tt := range tests {
		got := s.buildMorningDigest(tt.now)
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: want %q in digest:\n%s", tt.name, w, got)
			}
		}
		for _, w := range tt.notWant {
			if strings.Contains(got, w) {
				t.Errorf("%s: did not want %q in digest:\n%s", tt.name, w, got)
			}
		}
	}
}
