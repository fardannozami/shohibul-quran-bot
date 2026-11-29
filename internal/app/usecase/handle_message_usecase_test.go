package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fardannozami/shohibul-quran-bot/internal/domain"
)

type mockRepo struct {
	domain.BotRepository
	user *domain.User
}

func (m *mockRepo) GetUser(ctx context.Context, id string, groupID string) (*domain.User, error) {
	return m.user, nil
}

func (m *mockRepo) CreateUser(ctx context.Context, user *domain.User) error {
	m.user = user
	return nil
}

func (m *mockRepo) UpdateUser(ctx context.Context, user *domain.User) error {
	m.user = user
	return nil
}

func (m *mockRepo) ResolveLIDToPhone(ctx context.Context, lid string) string {
	return lid
}

func (m *mockRepo) GetDailyProgress(ctx context.Context, userID string, groupID string, date time.Time) (*domain.DailyProgress, error) {
	return nil, nil
}

func (m *mockRepo) GetBadgesByUser(ctx context.Context, userID string, groupID string) ([]*domain.BadgeLog, error) {
	return nil, nil
}

func TestHandleSetTarget(t *testing.T) {
	repo := &mockRepo{}
	uc := &HandleMessageUsecase{
		repo: repo,
	}

	ctx := context.Background()
	userID := "user123"
	name := "Alice"
	groupID := "group456"

	t.Run("Set target pages", func(t *testing.T) {
		resp, err := uc.Execute(ctx, userID, name, "!settarget 10 halaman", groupID)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if !strings.Contains(resp, "10 halaman") {
			t.Errorf("expected response to contain 10 halaman, got %s", resp)
		}
		if repo.user.DailyTarget != 10 {
			t.Errorf("expected DailyTarget to be 10, got %d", repo.user.DailyTarget)
		}
	})

	t.Run("Set target juz", func(t *testing.T) {
		resp, err := uc.Execute(ctx, userID, name, "!settarget 1 juz", groupID)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if !strings.Contains(resp, "20 halaman") {
			t.Errorf("expected response to contain 20 halaman, got %s", resp)
		}
		if repo.user.DailyTarget != 20 {
			t.Errorf("expected DailyTarget to be 20, got %d", repo.user.DailyTarget)
		}
	})

	t.Run("Reset target", func(t *testing.T) {
		resp, err := uc.Execute(ctx, userID, name, "!settarget 0", groupID)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if !strings.Contains(resp, "dihapus") {
			t.Errorf("expected response to contain 'dihapus', got %s", resp)
		}
		if repo.user.DailyTarget != 0 {
			t.Errorf("expected DailyTarget to be 0, got %d", repo.user.DailyTarget)
		}
	})
	t.Run("Help command / !cara", func(t *testing.T) {
		resp, err := uc.Execute(ctx, userID, name, "!cara", groupID)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if !strings.Contains(resp, "CARA PENGGUNAAN") {
			t.Errorf("expected response to contain 'CARA PENGGUNAAN', got %s", resp)
		}
		if !strings.Contains(resp, "Single Surah") {
			t.Errorf("expected response to contain 'Single Surah', got %s", resp)
		}
		if !strings.Contains(resp, "Multiple Surah") {
			t.Errorf("expected response to contain 'Multiple Surah', got %s", resp)
		}
	})

	t.Run("Stats with target progress", func(t *testing.T) {
		// Set target first
		_, _ = uc.Execute(ctx, userID, name, "!settarget 10", groupID)
		
		resp, err := uc.Execute(ctx, userID, name, "!stats", groupID)
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
		if !strings.Contains(resp, "🎯  Target: *10 hlm*") {
			t.Errorf("expected response to contain target info, got %s", resp)
		}
	})
}

type dmMockRepo struct {
	mockRepo
	subs      map[string]string
	reminders map[string]string
}

func (m *dmMockRepo) SetDMSubscription(ctx context.Context, userID, chatJID string) error {
	m.subs[userID] = chatJID
	return nil
}

func (m *dmMockRepo) DeleteDMSubscription(ctx context.Context, userID string) error {
	delete(m.subs, userID)
	return nil
}

func (m *dmMockRepo) GetDMSubscription(ctx context.Context, userID string) (string, error) {
	return m.subs[userID], nil
}

func TestExecuteDMOptIn(t *testing.T) {
	repo := &dmMockRepo{subs: map[string]string{}, reminders: map[string]string{}}
	uc := &HandleMessageUsecase{repo: repo}
	ctx := context.Background()
	userID, chat := "628123", "628123@s.whatsapp.net"

	resp, _ := uc.ExecuteDM(ctx, userID, "Alice", "halo", chat)
	if !strings.Contains(resp, "#aktif") {
		t.Errorf("expected opt-in hint for unsubscribed user, got %q", resp)
	}

	resp, _ = uc.ExecuteDM(ctx, userID, "Alice", " #Aktif ", chat)
	if repo.subs[userID] != chat || !strings.Contains(resp, "DM sudah aktif") {
		t.Errorf("expected subscription stored, got subs=%v resp=%q", repo.subs, resp)
	}

	if resp, _ = uc.ExecuteDM(ctx, userID, "Alice", "terima kasih", chat); resp != "" {
		t.Errorf("expected no reply for subscribed user's chit-chat, got %q", resp)
	}

	uc.ExecuteDM(ctx, userID, "Alice", "#stop", chat)
	if _, ok := repo.subs[userID]; ok {
		t.Errorf("expected subscription removed")
	}
}

func (m *dmMockRepo) SetReadingReminder(ctx context.Context, userID, chatJID string) error {
	m.reminders[userID] = chatJID
	return nil
}

func (m *dmMockRepo) DeleteReadingReminder(ctx context.Context, userID string) error {
	delete(m.reminders, userID)
	return nil
}

func (m *dmMockRepo) GetReadingReminder(ctx context.Context, userID string) (*domain.ReadingReminder, error) {
	chat, ok := m.reminders[userID]
	if !ok {
		return nil, nil
	}
	return &domain.ReadingReminder{UserID: userID, ChatJID: chat}, nil
}

func TestExecuteDMReadingReminder(t *testing.T) {
	repo := &dmMockRepo{subs: map[string]string{}, reminders: map[string]string{}}
	uc := &HandleMessageUsecase{repo: repo}
	ctx := context.Background()
	userID, chat := "628123", "628123@s.whatsapp.net"

	resp, _ := uc.ExecuteDM(ctx, userID, "Alice", "halo", chat)
	if !strings.Contains(resp, "#pengingat") {
		t.Errorf("expected reminder hint for new user, got %q", resp)
	}

	resp, _ = uc.ExecuteDM(ctx, userID, "Alice", "#Pengingat", chat)
	if repo.reminders[userID] != chat || !strings.Contains(resp, "pengingat baca Qur'an personal sudah aktif") {
		t.Errorf("expected reminder stored, got reminders=%v resp=%q", repo.reminders, resp)
	}

	if resp, _ = uc.ExecuteDM(ctx, userID, "Alice", "makasih", chat); resp != "" {
		t.Errorf("expected no reply for reminder subscriber's chit-chat, got %q", resp)
	}

	uc.ExecuteDM(ctx, userID, "Alice", "#stoppengingat", chat)
	if _, ok := repo.reminders[userID]; ok {
		t.Errorf("expected reminder removed by #stoppengingat")
	}

	uc.ExecuteDM(ctx, userID, "Alice", "#pengingat", chat)
	uc.ExecuteDM(ctx, userID, "Alice", "#aktif", chat)
	uc.ExecuteDM(ctx, userID, "Alice", "#stop", chat)
	if len(repo.reminders) != 0 || len(repo.subs) != 0 {
		t.Errorf("expected #stop to remove everything, got subs=%v reminders=%v", repo.subs, repo.reminders)
	}
}
