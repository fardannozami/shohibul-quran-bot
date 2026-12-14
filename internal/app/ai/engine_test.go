package ai

import "testing"

func TestSummaryLength(t *testing.T) {
	cases := map[string]string{
		"5":     "3-5 kalimat",
		"1-5":   "5-8 kalimat",
		"1-10":  "5-8 kalimat",
		"1-30":  "2-3 paragraf (total sekitar 10-15 kalimat)",
		"10-10": "3-5 kalimat",
	}
	for label, want := range cases {
		if got := summaryLength(label); got != want {
			t.Errorf("summaryLength(%q) = %q, want %q", label, got, want)
		}
	}
}
