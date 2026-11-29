package scheduler

import (
	"context"
	"log"
	"math/rand/v2"
	"time"

	"github.com/fardannozami/shohibul-quran-bot/internal/domain"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

// Jendela waktu pengingat personal: jam acak antara 07:00 dan 18:00.
const (
	personalStartHour = 7
	personalEndHour   = 18
)

// personalReminderInfo ditempel di pengingat grup jam 18:00 supaya member tahu
// cara mengaktifkan pengingat personal. Bot tidak pernah DM duluan: user harus
// chat bot dulu.
const personalReminderInfo = "\n\n🔔 Mau diingatkan baca Qur'an secara personal setiap hari? Chat pribadi nomor bot ini & ketik *#pengingat*"

// runPersonalReminders checks every minute and DMs each opted-in user once a
// day at a random time between 07:00 and 18:00. Times are re-rolled daily and
// kept in memory; the sent date is persisted so a restart never double-sends.
func (s *CronService) runPersonalReminders(ctx context.Context) {
	log.Println("Personal reading reminders enabled (07:00-18:00, random time)")
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	day := ""
	slots := map[string]time.Time{}
	for {
		now := time.Now()
		if today := now.Format("2006-01-02"); today != day {
			day = today
			slots = map[string]time.Time{}
		}
		s.tickPersonalReminders(ctx, now, slots)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *CronService) tickPersonalReminders(ctx context.Context, now time.Time, slots map[string]time.Time) {
	start, end := personalWindow(now)
	if now.Before(start) {
		return
	}

	list, err := s.repo.ListReadingReminders(ctx)
	if err != nil {
		log.Printf("Failed to list reading reminders: %v", err)
		return
	}

	today := now.Format("2006-01-02")
	for _, rr := range list {
		if rr.LastSent == today {
			continue
		}
		at, ok := slots[rr.UserID]
		if !ok {
			// Jangan jadwalkan slot baru setelah jendela tutup (mis. user
			// baru aktif jam 19:00 atau bot restart sore hari): mulai besok.
			if !now.Before(end) {
				continue
			}
			at = randomReminderTime(now, start, end, rand.Int64N)
			slots[rr.UserID] = at
			log.Printf("Personal reminder for %s scheduled at %s", rr.UserID, at.Format("15:04"))
		}
		// Slot yang sudah terjadwal tetap dikirim walau tick-nya sedikit
		// lewat 18:00, agar slot di menit terakhir tidak terlewat.
		if now.Before(at) {
			continue
		}
		s.sendPersonalReminder(ctx, rr, now)
	}
}

func (s *CronService) sendPersonalReminder(ctx context.Context, rr *domain.ReadingReminder, now time.Time) {
	today := now.Format("2006-01-02")
	// Tandai terkirim apa pun hasilnya, agar kegagalan kirim tidak diulang
	// setiap menit sepanjang hari.
	defer func() {
		if err := s.repo.MarkReadingReminderSent(ctx, rr.UserID, today); err != nil {
			log.Printf("Failed to mark reading reminder sent for %s: %v", rr.UserID, err)
		}
	}()

	if s.reportedToday(ctx, rr.UserID, now) {
		log.Printf("Skipping personal reminder for %s: already reported today", rr.UserID)
		return
	}

	jid, err := types.ParseJID(rr.ChatJID)
	if err != nil {
		log.Printf("Invalid reminder chat JID %s: %v", rr.ChatJID, err)
		return
	}
	text := s.buildPersonalReminder()
	if _, err := s.client.SendMessage(ctx, jid, &waE2E.Message{Conversation: &text}); err != nil {
		log.Printf("Failed to send personal reminder to %s: %v", rr.ChatJID, err)
		return
	}
	log.Printf("Personal reminder sent to %s", rr.UserID)
}

// reportedToday reports whether the user already submitted a reading report
// today in any group, in which case the reminder is unnecessary.
func (s *CronService) reportedToday(ctx context.Context, userID string, now time.Time) bool {
	latest, err := s.repo.GetLatestReport(ctx, userID)
	if err != nil || latest == nil || latest.Date.IsZero() {
		return false
	}
	return latest.Date.In(now.Location()).Format("2006-01-02") == now.Format("2006-01-02")
}

var personalOpeners = []string{
	"📖 *Assalamu'alaikum!* Sudah baca Al-Qur'an hari ini?",
	"📖 *Assalamu'alaikum, Shohibul Qur'an!* Yuk sempatkan tilawah hari ini.",
	"📖 *Pengingat kecil* — sudahkah kita menyapa Al-Qur'an hari ini?",
	"📖 *Assalamu'alaikum!* Luangkan waktu sebentar untuk Al-Qur'an, walau hanya beberapa ayat.",
}

func (s *CronService) buildPersonalReminder() string {
	msg := personalOpeners[rand.IntN(len(personalOpeners))]
	if s.motEngine != nil {
		if m := s.motEngine.GetRandomMotivation(); m != "" {
			msg += "\n\n" + m
		}
	}
	msg += "\n\nSetelah baca, jangan lupa lapor di grup ya. Contoh: *Alhamdulillah 5 halaman*"
	msg += "\n\n_Ketik #stoppengingat untuk mematikan pengingat ini._"
	return msg
}

// personalWindow returns today's [07:00, 18:00) window in now's location.
func personalWindow(now time.Time) (start, end time.Time) {
	y, m, d := now.Date()
	start = time.Date(y, m, d, personalStartHour, 0, 0, 0, now.Location())
	end = time.Date(y, m, d, personalEndHour, 0, 0, 0, now.Location())
	return start, end
}

// randomReminderTime picks a uniformly random time in [max(now, start), end).
// int64n must return a value in [0, n).
func randomReminderTime(now, start, end time.Time, int64n func(int64) int64) time.Time {
	from := start
	if now.After(from) {
		from = now
	}
	span := end.Sub(from)
	if span <= 0 {
		return from
	}
	return from.Add(time.Duration(int64n(int64(span))))
}
