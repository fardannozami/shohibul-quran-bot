package ramadhan

import (
	"strings"
	"testing"
	"time"
)

func TestEveningAmalan(t *testing.T) {
	t.Setenv("RAMADHAN_DATE", "2027-02-08")
	t.Setenv("RAJAB_DATE", "2026-12-10")
	t.Setenv("SYABAN_DATE", "2027-01-09")
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 19, 0, 0, 0, time.Local) }

	tests := []struct {
		name    string
		now     time.Time
		want    []string
		notWant []string
	}{
		{"before rajab", at(2026, 12, 8), nil, nil},
		{"malam 1 rajab", at(2026, 12, 9), []string{"Malam 1 Rajab", "bulan haram", AmalanRajab[0], "60 hari lagi"}, nil},
		{"malam 13 rajab", at(2026, 12, 21), []string{"Malam 13 Rajab", "Ayyamul Bidh* (tanggal 13)"}, []string{"Senin", "Kamis"}},
		{"malam 15 rajab (kamis)", at(2026, 12, 23), []string{"Ayyamul Bidh* (tanggal 15) sekaligus *Kamis*"}, nil},
		{"malam senin", at(2026, 12, 27), []string{"puasa sunnah* *Senin*"}, nil},
		{"malam 30 rajab", at(2027, 1, 7), []string{"Malam 30 Rajab"}, []string{"Sya'ban*"}},
		{"malam 1 syaban", at(2027, 1, 8), []string{"Malam 1 Sya'ban", AmalanSyaban[0]}, nil},
		{"malam 30 syaban", at(2027, 2, 6), []string{"Malam 30 Sya'ban", "Jangan mendahului Ramadhan"}, []string{"Besok bisa"}},
		{"malam 1 ramadhan", at(2027, 2, 7), []string{"MALAM 1 RAMADHAN", "tarawih"}, nil},
		{"ramadhan", at(2027, 2, 8), nil, nil},
	}
	for _, tt := range tests {
		got := EveningAmalan(tt.now)
		if tt.want == nil && got != "" {
			t.Errorf("%s: want no message, got:\n%s", tt.name, got)
		}
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: want %q in message:\n%s", tt.name, w, got)
			}
		}
		for _, w := range tt.notWant {
			if strings.Contains(got, w) {
				t.Errorf("%s: did not want %q in message:\n%s", tt.name, w, got)
			}
		}
	}
}
