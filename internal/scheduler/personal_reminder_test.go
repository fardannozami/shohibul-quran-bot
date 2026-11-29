package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/fardannozami/shohibul-quran-bot/internal/domain"
)

func TestRandomReminderTime(t *testing.T) {
	day := func(h, m int) time.Time { return time.Date(2026, 11, 29, h, m, 0, 0, time.Local) }
	start, end := personalWindow(day(5, 0))
	if !start.Equal(day(7, 0)) || !end.Equal(day(18, 0)) {
		t.Fatalf("unexpected window %v - %v", start, end)
	}

	lowest := func(int64) int64 { return 0 }
	highest := func(n int64) int64 { return n - 1 }

	// Sebelum jendela: rentang penuh 07:00-18:00.
	if got := randomReminderTime(day(5, 0), start, end, lowest); !got.Equal(start) {
		t.Errorf("before window, lowest: want %v, got %v", start, got)
	}
	if got := randomReminderTime(day(5, 0), start, end, highest); !got.Before(end) || got.Before(day(17, 59)) {
		t.Errorf("before window, highest: want just before 18:00, got %v", got)
	}

	// Di tengah jendela: tidak boleh memilih waktu yang sudah lewat.
	now := day(12, 30)
	if got := randomReminderTime(now, start, end, lowest); !got.Equal(now) {
		t.Errorf("mid window, lowest: want %v, got %v", now, got)
	}

	// Setelah jendela tutup: tidak panic, kembalikan now.
	late := day(19, 0)
	if got := randomReminderTime(late, start, end, highest); !got.Equal(late) {
		t.Errorf("after window: want %v, got %v", late, got)
	}
}

type reminderMockRepo struct {
	domain.BotRepository
	reminders []*domain.ReadingReminder
	latest    *domain.ReportLog
	sent      map[string]string
}

func (m *reminderMockRepo) ListReadingReminders(ctx context.Context) ([]*domain.ReadingReminder, error) {
	return m.reminders, nil
}

func (m *reminderMockRepo) MarkReadingReminderSent(ctx context.Context, userID, date string) error {
	m.sent[userID] = date
	return nil
}

func (m *reminderMockRepo) GetLatestReport(ctx context.Context, userID string) (*domain.ReportLog, error) {
	return m.latest, nil
}

func TestTickPersonalReminders(t *testing.T) {
	ctx := context.Background()
	at := func(h, m int) time.Time { return time.Date(2026, 11, 29, h, m, 0, 0, time.Local) }

	newRepo := func() *reminderMockRepo {
		return &reminderMockRepo{
			reminders: []*domain.ReadingReminder{{UserID: "u1", ChatJID: "u1@s.whatsapp.net"}},
			// Sudah lapor hari ini → pengingat dilewati tanpa menyentuh client WA.
			latest: &domain.ReportLog{Date: at(6, 0)},
			sent:   map[string]string{},
		}
	}

	t.Run("before window does nothing", func(t *testing.T) {
		repo := newRepo()
		s := &CronService{repo: repo}
		slots := map[string]time.Time{}
		s.tickPersonalReminders(ctx, at(6, 59), slots)
		if len(slots) != 0 || len(repo.sent) != 0 {
			t.Errorf("expected nothing scheduled before 07:00, got slots=%v sent=%v", slots, repo.sent)
		}
	})

	t.Run("schedules then fires when due", func(t *testing.T) {
		repo := newRepo()
		s := &CronService{repo: repo}
		slots := map[string]time.Time{}
		s.tickPersonalReminders(ctx, at(8, 0), slots)
		slot, ok := slots["u1"]
		if !ok || slot.Before(at(8, 0)) || !slot.Before(at(18, 0)) {
			t.Fatalf("expected slot within [08:00, 18:00), got %v (ok=%v)", slot, ok)
		}

		s.tickPersonalReminders(ctx, slot.Add(30*time.Second), slots)
		if repo.sent["u1"] != "2026-11-29" {
			t.Errorf("expected reminder marked sent, got %v", repo.sent)
		}
	})

	t.Run("already sent today is skipped", func(t *testing.T) {
		repo := newRepo()
		repo.reminders[0].LastSent = "2026-11-29"
		s := &CronService{repo: repo}
		slots := map[string]time.Time{}
		s.tickPersonalReminders(ctx, at(10, 0), slots)
		if len(slots) != 0 {
			t.Errorf("expected no slot for already-sent user, got %v", slots)
		}
	})

	t.Run("no new slot after window closes", func(t *testing.T) {
		repo := newRepo()
		s := &CronService{repo: repo}
		slots := map[string]time.Time{}
		s.tickPersonalReminders(ctx, at(18, 30), slots)
		if len(slots) != 0 || len(repo.sent) != 0 {
			t.Errorf("expected nothing after 18:00, got slots=%v sent=%v", slots, repo.sent)
		}
	})

	t.Run("slot scheduled before 18:00 still fires just after", func(t *testing.T) {
		repo := newRepo()
		s := &CronService{repo: repo}
		slots := map[string]time.Time{"u1": at(17, 59)}
		s.tickPersonalReminders(ctx, at(18, 0).Add(20*time.Second), slots)
		if repo.sent["u1"] != "2026-11-29" {
			t.Errorf("expected late tick to fire scheduled slot, got %v", repo.sent)
		}
	})
}
