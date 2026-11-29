package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fardannozami/shohibul-quran-bot/internal/domain"
)

type warmupMockRepo struct {
	mockRepo
	summaries  []*domain.ReadingSummary
	gotStart   time.Time
	gotEnd     time.Time
	queryCount int
}

func (m *warmupMockRepo) GetReadingSummaryInRange(ctx context.Context, start, end time.Time, groupID string) ([]*domain.ReadingSummary, error) {
	m.gotStart, m.gotEnd = start, end
	m.queryCount++
	return m.summaries, nil
}

func (m *warmupMockRepo) GetAllUsers(ctx context.Context, groupID string) ([]*domain.User, error) {
	return []*domain.User{{ID: "u1", Name: "Alice"}, {ID: "u2", Name: "Budi"}}, nil
}

func TestWarmupLeaderboard(t *testing.T) {
	t.Setenv("RAMADHAN_DATE", "2027-02-08")
	t.Setenv("RAMADHAN_WARMUP_DAYS", "30")
	ctx := context.Background()
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 9, 0, 0, 0, time.Local) }

	t.Run("before warmup", func(t *testing.T) {
		repo := &warmupMockRepo{}
		uc := &HandleMessageUsecase{repo: repo}
		resp, err := uc.handleWarmupLeaderboard(ctx, "g", at(2026, 11, 29))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(resp, "9 Januari 2027") || !strings.Contains(resp, "41 hari lagi") {
			t.Errorf("unexpected response: %s", resp)
		}
		if repo.queryCount != 0 {
			t.Error("should not query before warmup")
		}
	})

	t.Run("during warmup", func(t *testing.T) {
		repo := &warmupMockRepo{summaries: []*domain.ReadingSummary{
			{UserID: "u2", Pages: 50, ActiveDays: 5},
			{UserID: "u1", Pages: 20, ActiveDays: 3},
			{UserID: "u3", Pages: 4, ActiveDays: 1},
		}}
		uc := &HandleMessageUsecase{repo: repo}
		resp, err := uc.handleWarmupLeaderboard(ctx, "g", at(2027, 1, 13))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"Hari ke-5 dari 30", "🥇 *Budi*", "50 halaman  •  5/5 hari aktif", "🥈 *Alice*", "🥉 *u3*", "minimal 24 hari"} {
			if !strings.Contains(resp, want) {
				t.Errorf("want %q in %s", want, resp)
			}
		}
		if repo.gotStart.Format("2006-01-02") != "2027-01-09" {
			t.Errorf("unexpected range start %v", repo.gotStart)
		}
	})

	t.Run("during ramadhan uses final standings", func(t *testing.T) {
		repo := &warmupMockRepo{}
		uc := &HandleMessageUsecase{repo: repo}
		resp, err := uc.handleWarmupLeaderboard(ctx, "g", at(2027, 2, 15))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(resp, "Hari ke-30 dari 30") {
			t.Errorf("unexpected response: %s", resp)
		}
		if repo.gotEnd.Format("2006-01-02") != "2027-02-07" {
			t.Errorf("range end should be the day before Ramadhan, got %v", repo.gotEnd)
		}
	})
}

func TestPersiapanCommand(t *testing.T) {
	uc := &HandleMessageUsecase{repo: &warmupMockRepo{}}
	resp, err := uc.Execute(context.Background(), "u1", "Alice", "#persiapan", "g")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp, "CHECKLIST PERSIAPAN RAMADHAN") {
		t.Errorf("unexpected response: %s", resp)
	}
}
