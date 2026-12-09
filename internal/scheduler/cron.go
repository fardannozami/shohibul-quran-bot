package scheduler

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/fardannozami/shohibul-quran-bot/internal/app/kajian"
	"github.com/fardannozami/shohibul-quran-bot/internal/app/motivation"
	"github.com/fardannozami/shohibul-quran-bot/internal/app/prayer"
	"github.com/fardannozami/shohibul-quran-bot/internal/app/ramadhan"
	"github.com/fardannozami/shohibul-quran-bot/internal/app/sunnah"
	"github.com/fardannozami/shohibul-quran-bot/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

// Nama slot notifikasi yang bisa dimatikan lewat ENV DISABLED_NOTIFS.
const (
	NotifPagi      = "pagi"      // 07:00 — ayat/hadist, kajian, countdown & persiapan Ramadhan, pengingat dhuha
	NotifPengingat = "pengingat" // 18:00 — mention member yang belum laporan
	NotifAmalan    = "amalan"    // 19:00 — amalan Rajab & Sya'ban menuju Ramadhan
	NotifMalam     = "malam"     // 21:00 — sunnah tidur / malam Jum'at
	NotifPersonal  = "personal"  // 07:00-18:00 (jam acak) — pengingat baca Qur'an via DM bagi yang opt-in
)

type CronService struct {
	client       *whatsmeow.Client
	repo         domain.BotRepository
	motEngine    *motivation.Engine
	prayerEngine *prayer.Engine
	kajianEngine *kajian.Engine
	sunnahEngine *sunnah.Engine
	groupIDs     []string
	disabled     map[string]bool
}

func NewCronService(client *whatsmeow.Client, repo domain.BotRepository, motEngine *motivation.Engine, prayerEngine *prayer.Engine, kajianEngine *kajian.Engine, sunnahEngine *sunnah.Engine, groupIDs []string, disabled map[string]bool) *CronService {
	return &CronService{
		client:       client,
		repo:         repo,
		motEngine:    motEngine,
		prayerEngine: prayerEngine,
		kajianEngine: kajianEngine,
		sunnahEngine: sunnahEngine,
		groupIDs:     groupIDs,
		disabled:     disabled,
	}
}

func (s *CronService) Start(ctx context.Context) {
	// Pengingat personal hanya dikirim ke user yang sudah chat bot duluan
	// (#pengingat), jadi tidak bergantung pada konfigurasi grup.
	if s.enabled(NotifPersonal) {
		go s.runPersonalReminders(ctx)
	}

	if len(s.groupIDs) == 0 {
		log.Println("No group IDs configured, skipping cron jobs")
		return
	}

	// Broadcast dibatasi agar grup tidak dibanjiri pesan bot: pagi (07:00),
	// pengingat laporan (18:00), amalan (19:00, hanya Rajab & Sya'ban), dan
	// malam (21:00).
	if s.enabled(NotifPagi) {
		go s.runDailyJob(ctx, 7, 0, "morning digest", s.executeMorningDigest)
	}
	if s.enabled(NotifPengingat) {
		go s.runDailyJob(ctx, 18, 0, "daily reminder", s.executeReminder)
	}
	if s.enabled(NotifAmalan) {
		go s.runDailyJob(ctx, 19, 0, "amalan reminder", s.executeAmalanReminder)
	}
	if s.enabled(NotifMalam) {
		go s.runDailyJob(ctx, 21, 0, "night message", s.executeNightMessage)
	}
}

func (s *CronService) enabled(name string) bool {
	return !s.disabled[name]
}

// runDailyJob runs fn every day at hour:minute (local time).
func (s *CronService) runDailyJob(ctx context.Context, hour, minute int, label string, fn func(context.Context)) {
	for {
		now := time.Now()
		target := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
		if !target.After(now) {
			target = target.AddDate(0, 0, 1)
		}

		log.Printf("Next %s at %v", label, target)
		select {
		case <-ctx.Done():
			return
		case <-time.After(target.Sub(now)):
			fn(ctx)
		}
	}
}

func (s *CronService) executeReminder(ctx context.Context) {
	log.Println("Executing daily reminder...")

	for _, gid := range s.groupIDs {
		groupJID, err := types.ParseJID(gid)
		if err != nil {
			log.Printf("Invalid group ID %s: %v", gid, err)
			continue
		}

		groupInfo, err := s.client.GetGroupInfo(ctx, groupJID)
		if err != nil {
			log.Printf("Failed to get group info for %s: %v", gid, err)
			continue
		}

		today := time.Now().Truncate(24 * time.Hour)
		var reported []string
		var jids []string

		for _, participant := range groupInfo.Participants {
			phone := participant.JID.User
			userID := s.repo.ResolveLIDToPhone(ctx, phone)

			dp, err := s.repo.GetDailyProgress(ctx, userID, gid, today)
			if err == nil && dp != nil && dp.ReportsCount > 0 {
				reported = append(reported, fmt.Sprintf("@%s", phone))
				jids = append(jids, participant.JID.String())
			}
		}

		if len(reported) > 0 {
			msg := fmt.Sprintf("Assalamu'alaikum, udah jam 18:00 nih.\nMasyaAllah, yang sudah lapor ngaji hari ini: %s\n\nBagi yang belum, yuk sempatkan baca Al-Qur'an hari ini ya!\nKetik: *Alhamdulillah 1 juz*"+personalReminderInfo, formatList(reported))
			s.sendToGroup(ctx, gid, msg, jids)
		} else {
			msg := "Assalamu'alaikum, udah jam 18:00 nih.\nBelum ada laporan ngaji hari ini. Yuk sempatkan baca Al-Qur'an hari ini ya!\nKetik: *Alhamdulillah 1 juz*" + personalReminderInfo
			s.sendToGroup(ctx, gid, msg, nil)
		}
	}
}

func (s *CronService) sendToGroup(ctx context.Context, gid string, text string, mentions []string) {
	groupJID, err := types.ParseJID(gid)
	if err != nil {
		log.Printf("Invalid group ID %s: %v", gid, err)
		return
	}

	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        &text,
			ContextInfo: &waE2E.ContextInfo{},
		},
	}

	if len(mentions) > 0 {
		msg.ExtendedTextMessage.ContextInfo.MentionedJID = mentions
	}

	_, err = s.client.SendMessage(ctx, groupJID, msg)
	if err != nil {
		log.Printf("Failed to send scheduled message to %s: %v", gid, err)
	}
}

func (s *CronService) broadcast(ctx context.Context, msg string) {
	for _, gid := range s.groupIDs {
		s.sendToGroup(ctx, gid, msg, nil)
	}
}

// executeMorningDigest menggabungkan countdown Ramadhan, ayat/hadist, kajian,
// dan pengingat dhuha menjadi satu pesan pagi.
func (s *CronService) executeMorningDigest(ctx context.Context) {
	log.Println("Executing morning digest...")
	now := time.Now()
	digest := s.buildMorningDigest(now)
	for _, gid := range s.groupIDs {
		s.sendToGroup(ctx, gid, digest+s.milestoneRecap(ctx, gid, now), nil)
	}
}

// milestoneRecap returns the group's reading recap appended to the morning
// digest on Ramadhan milestone days (H-60/30/10/1), or "" on other days.
func (s *CronService) milestoneRecap(ctx context.Context, gid string, now time.Time) string {
	start := ramadhan.StartDate()
	if ramadhan.MilestoneMessage(ramadhan.DaysUntil(start, now)) == "" {
		return ""
	}
	from := ramadhan.WarmupStart(start, ramadhan.WarmupDays())
	label := "Sejak masa pemanasan"
	if now.Before(from) {
		from = start.AddDate(0, 0, -ramadhan.CountdownHorizon)
		label = "Sejak H-100"
	}
	pages, err := s.repo.GetTotalPagesInRange(ctx, from, now, gid)
	if err != nil {
		log.Printf("Failed to get milestone recap for %s: %v", gid, err)
		return ""
	}
	if pages == 0 {
		return ""
	}
	return fmt.Sprintf("\n\n📊 %s, grup ini sudah tilawah *%d halaman (≈%.1f juz)*. MasyaAllah, terus semangat!", label, pages, float64(pages)/20)
}

func (s *CronService) buildMorningDigest(now time.Time) string {
	var b strings.Builder
	b.WriteString("🌅 *Assalamu'alaikum, Shohibul Qur'an!*\n")

	start := ramadhan.StartDate()
	days := ramadhan.DaysUntil(start, now)
	if milestone := ramadhan.MilestoneMessage(days); milestone != "" {
		b.WriteString("\n" + milestone + "\n")
	} else if line := ramadhan.CountdownLine(start, now); line != "" {
		b.WriteString("\n" + line + "\n")
	}
	if warmupDays := ramadhan.WarmupDays(); days == warmupDays {
		b.WriteString("\n" + ramadhan.WarmupAnnouncement(warmupDays) + "\n")
	}
	if days > 0 && days <= ramadhan.CountdownHorizon {
		b.WriteString("\n✅ *Persiapan Ramadhan*\n" + ramadhan.TipOfDay(now) + "\n")
	}

	b.WriteString("\n💎 *Mutiara Hari Ini*\n")
	b.WriteString(s.motEngine.GetRandomMotivation() + "\n")

	if item := s.kajianEngine.GetRandomItem(); item != nil {
		fmt.Fprintf(&b, "\n📚 *Kajian: %s*\n%s\n", item.Title, item.Excerpt)
		if item.Link != "" {
			fmt.Fprintf(&b, "🔗 %s\n", item.Link)
		}
	}

	b.WriteString("\n☀️ Jangan lupa *Shalat Dhuha* ya")
	if keutamaan := s.prayerEngine.GetRandomKeutamaan(s.prayerEngine.GetNotificationByName("Shalat Dhuha")); keutamaan != "" {
		b.WriteString(" — " + keutamaan)
	}
	b.WriteString("\n\n📖 Selamat tilawah, semoga istiqamah hari ini! 🤲")
	return b.String()
}

// executeAmalanReminder mengirim pengingat amalan Rajab/Sya'ban pukul 19:00.
// Di luar malam 1 Rajab s.d. malam 1 Ramadhan tidak ada pesan yang dikirim.
func (s *CronService) executeAmalanReminder(ctx context.Context) {
	msg := ramadhan.EveningAmalan(time.Now())
	if msg == "" {
		return
	}
	log.Println("Executing amalan reminder...")
	s.broadcast(ctx, msg)
}

// executeNightMessage mengirim konten malam Jum'at pada hari Kamis, dan
// sunnah sebelum tidur pada hari lainnya.
func (s *CronService) executeNightMessage(ctx context.Context) {
	log.Println("Executing night message...")
	s.broadcast(ctx, s.buildNightMessage(time.Now()))
}

func (s *CronService) buildNightMessage(now time.Time) string {
	if now.Weekday() == time.Thursday {
		if day := s.sunnahEngine.GetSpecialDay("Malam Jum'at"); day != nil {
			msg := fmt.Sprintf("🌙 *%s* 🌙\n\n%s\n\n", day.Name, day.Message)
			for i, item := range day.Items {
				msg += fmt.Sprintf("%d. %s\n\n", i+1, item)
			}
			msg += "Semoga kita semua dapat mengamalkannya. 🤲"
			return msg
		}
	}

	sunnah := s.sunnahEngine.GetRandomSleepSunnah()
	return fmt.Sprintf("🌙 *Sunnah Sebelum Tidur* 🌙\n\n*%s*\n\n%s\n\nSemoga kita semua istiqamah dalam mengamalkan sunnah Nabi SAW. 🤲", sunnah.Title, sunnah.Message)
}

func formatList(items []string) string {
	resp := ""
	for _, item := range items {
		resp += item + " "
	}
	return resp
}
