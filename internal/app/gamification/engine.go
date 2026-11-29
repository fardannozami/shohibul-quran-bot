package gamification

import (
	"context"
	"fmt"
	"time"

	"github.com/fardannozami/shohibul-quran-bot/internal/app/ramadhan"
	"github.com/fardannozami/shohibul-quran-bot/internal/domain"
	"github.com/fardannozami/shohibul-quran-bot/internal/parser"
)

// TafsirSummarizer produces a short tafsir summary for a surah:ayah (or a
// whole ayah range) so report replies can be enriched with reading insight.
type TafsirSummarizer interface {
	Summarize(ctx context.Context, surahNum, ayahNum int) (string, error)
	SummarizeRange(ctx context.Context, surahNum, startAyah, endAyah int) (string, error)
}

type Engine struct {
	repo   domain.BotRepository
	tafsir TafsirSummarizer
}

func NewEngine(repo domain.BotRepository) *Engine {
	return &Engine{repo: repo}
}

// SetTafsir attaches a tafsir summarizer used to enrich surah-based reports.
func (e *Engine) SetTafsir(t TafsirSummarizer) {
	e.tafsir = t
}

// ProcessReports computes XP, streaks, and badges for potentially multiple incoming reports in one message.
// Returns a structured message string for reporting back to the user.
func (e *Engine) ProcessReports(ctx context.Context, userID, name string, results []parser.ParseResult, messageText string, groupID string) (string, error) {
	if len(results) == 0 {
		return "", fmt.Errorf("no parse results to process")
	}

	totalNewPages := 0
	durationMinutes := 0
	for _, r := range results {
		totalNewPages += r.Pages
		if r.DurationMinutes > durationMinutes {
			durationMinutes = r.DurationMinutes
		}
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	yesterday := today.AddDate(0, 0, -1)

	// Ensure User exists for this group
	user, err := e.repo.GetUser(ctx, userID, groupID)
	if err != nil {
		return "", err
	}

	if user == nil {
		user = &domain.User{
			ID:       userID,
			GroupID:  groupID,
			Phone:    e.repo.ResolveLIDToPhone(ctx, userID), // simple mapping
			Name:     name,
			XP:       0,
			Level:    1,
			Streak:   0,
			JoinedAt: now,
		}
		if err := e.repo.CreateUser(ctx, user); err != nil {
			return "", err
		}
	} else if user.Name != name {
		user.Name = name
		_ = e.repo.UpdateUser(ctx, user)
	}

	// Fetch today's progress to check if they already reported today in this group
	todayProgress, err := e.repo.GetDailyProgress(ctx, userID, groupID, today)
	if err != nil {
		return "", err
	}

	isNewStreak := false
	if todayProgress == nil || todayProgress.ReportsCount == 0 {
		// New report for today. Let's check yesterday's progress for streak logic in this group.
		yesterdayProgress, err := e.repo.GetDailyProgress(ctx, userID, groupID, yesterday)
		if err != nil {
			return "", err
		}

		if yesterdayProgress != nil && yesterdayProgress.Pages > 0 {
			// Streak continues
			user.Streak += 1
		} else {
			// Streak resets
			user.Streak = 1
			isNewStreak = true
		}
	}

	// Calculate XP: 10 base for reporting + 2 per page
	xpGained := 10 + (totalNewPages * 2)
	streakBonus := 0

	// If this is the first report of the day and they hit a 7-day milestone, give bonus
	if (todayProgress == nil || todayProgress.ReportsCount == 0) && user.Streak > 0 && user.Streak%7 == 0 {
		streakBonus = 20
		xpGained += streakBonus
	}

	user.XP += xpGained

	// Calculate Level: very simple 1 level = every 100 XP
	oldLevel := user.Level
	user.Level = (user.XP / 100) + 1

	// Save User
	if err := e.repo.UpdateUser(ctx, user); err != nil {
		return "", err
	}

	// Update Daily Progress
	if todayProgress == nil {
		todayProgress = &domain.DailyProgress{
			UserID:          userID,
			GroupID:         groupID,
			Date:            today,
			Pages:           totalNewPages,
			DurationMinutes: durationMinutes,
			ReportsCount:    1,
		}
	} else {
		todayProgress.Pages += totalNewPages
		todayProgress.DurationMinutes += durationMinutes
		todayProgress.ReportsCount += 1
	}

	if err := e.repo.UpsertDailyProgress(ctx, todayProgress); err != nil {
		return "", err
	}

	// Insert Report Log (one log entry for the whole message)
	reportLog := &domain.ReportLog{
		ID:              fmt.Sprintf("%s-%d", userID, now.UnixNano()),
		UserID:          userID,
		GroupID:         groupID,
		Pages:           totalNewPages,
		DurationMinutes: durationMinutes,
		Message:         messageText,
		Date:            now,
	}
	if err := e.repo.InsertReport(ctx, reportLog); err != nil {
		return "", err
	}

	// Check and Grant Badges in this group context
	badgeMsg := e.checkBadges(ctx, user, todayProgress, groupID)

	// Format response message
	resp := "📖 *Laporan Tilawah*\n"
	resp += fmt.Sprintf("*%s*:\n", name)
	for _, r := range results {
		if surahInfo := r.FormatSurahInfo(); surahInfo != "" {
			resp += fmt.Sprintf("- %s (%d hlm)\n", surahInfo, r.Pages)
		} else if r.ReportType == "juz" {
			resp += fmt.Sprintf("- %d hlm (Juz)\n", r.Pages)
		} else {
			resp += fmt.Sprintf("- %d hlm\n", r.Pages)
		}
	}
	if todayProgress.DurationMinutes > 0 {
		resp += fmt.Sprintf("Total hari ini: *%d hlm* (⏱️ %d menit)\n", todayProgress.Pages, todayProgress.DurationMinutes)
	} else {
		resp += fmt.Sprintf("Total hari ini: *%d hlm*\n", todayProgress.Pages)
	}
	if user.DailyTarget > 0 {
		progressBar := e.generateProgressBar(todayProgress.Pages, user.DailyTarget)
		status := "⏳"
		if todayProgress.Pages >= user.DailyTarget {
			status = "✅"
		}
		resp += fmt.Sprintf("🎯 Target harian: %d hlm\n%s %s %d/%d\n", user.DailyTarget, progressBar, status, todayProgress.Pages, user.DailyTarget)
	}

	if isNewStreak && user.Streak == 1 {
		resp += "🌱 Bismillah, awal istiqomah.\n"
	} else {
		resp += fmt.Sprintf("🔥 Istiqomah: *%d hari*\n", user.Streak)
	}

	resp += fmt.Sprintf("⭐ +%d XP | Total: %d | Lvl: %d\n", xpGained, user.XP, user.Level)
	if streakBonus > 0 {
		resp += fmt.Sprintf("🎁 Bonus: +%d XP\n", streakBonus)
	}

	if user.Level > oldLevel {
		resp += fmt.Sprintf("✨ *Level Up!* -> Lvl %d\n", user.Level)
	}

	if badgeMsg != "" {
		resp += badgeMsg
	}

	resp += "\nBarakallahu fiikum. 🤲"

	return resp, nil
}

func (e *Engine) checkBadges(ctx context.Context, user *domain.User, todayProgress *domain.DailyProgress, groupID string) string {
	var newBadges []string

	checkAndGrant := func(badgeName string, condition bool) {
		if !condition {
			return
		}
		// check if already has badge in this group
		existing, _ := e.repo.GetBadgesByUser(ctx, user.ID, groupID)
		for _, b := range existing {
			if b.Badge == badgeName {
				return
			}
		}

		// grant badge
		newBadge := &domain.BadgeLog{
			UserID:    user.ID,
			GroupID:   groupID,
			Badge:     badgeName,
			CreatedAt: time.Now(),
		}
		_ = e.repo.InsertBadge(ctx, newBadge)
		newBadges = append(newBadges, badgeName)
	}

	// Definitions
	checkAndGrant("🕌 Langkah Pertama — Bismillah, tilawah pertamamu tercatat!", user.XP > 0)
	checkAndGrant("🔥 Sahabat Qur'an — Istiqomah 7 hari berturut-turut", user.Streak >= 7)
	checkAndGrant("🌙 Ahlul Qur'an — Istiqomah 30 hari berturut-turut", user.Streak >= 30)
	checkAndGrant("📖 Pelajar Al-Qur'an — MasyaAllah, membaca 1 juz dalam sehari", todayProgress.Pages >= 20)
	checkAndGrant("📖 Hamalatul Qur'an — Luar biasa, membaca 2 juz dalam sehari", todayProgress.Pages >= 40)
	checkAndGrant("📖 Khadimul Qur'an — Tabarakallah, membaca 3 juz dalam sehari!", todayProgress.Pages >= 60)
	checkAndGrant("📖 Hafidzul Qur'an (Daily) — Allahu Akbar, membaca 5 juz dalam sehari!", todayProgress.Pages >= 100)
	checkAndGrant(SiapRamadhanBadge, e.qualifiesSiapRamadhan(ctx, user.ID, groupID, time.Now()))

	msg := ""
	if len(newBadges) > 0 {
		msg += "\n\n✨ *Alhamdulillah, pencapaian baru!* ✨"
		for _, b := range newBadges {
			msg += "\n" + b
		}
		msg += "\n\nSemoga menjadi amal jariyah dan syafaat di hari akhir 🤲"
	}
	return msg
}

// SiapRamadhanBadge is granted for staying consistent during the pre-Ramadhan warm-up.
const SiapRamadhanBadge = "🌱 Siap Ramadhan — istiqamah tilawah di masa pemanasan Ramadhan"

// qualifiesSiapRamadhan reports whether the user, during the warm-up period,
// has been active on at least 80% of the warm-up days so far.
func (e *Engine) qualifiesSiapRamadhan(ctx context.Context, userID, groupID string, now time.Time) bool {
	start := ramadhan.StartDate()
	warmupDays := ramadhan.WarmupDays()
	if !ramadhan.InWarmup(start, now, warmupDays) {
		return false
	}
	minDays := ramadhan.BadgeMinActiveDays(warmupDays)
	if ramadhan.WarmupElapsed(start, now, warmupDays) < minDays {
		return false
	}
	summaries, err := e.repo.GetReadingSummaryInRange(ctx, ramadhan.WarmupStart(start, warmupDays), now, groupID)
	if err != nil {
		return false
	}
	for _, s := range summaries {
		if s.UserID == userID {
			return s.ActiveDays >= minDays
		}
	}
	return false
}

// HasTafsir reports whether a tafsir summarizer is configured.
func (e *Engine) HasTafsir() bool {
	return e.tafsir != nil
}

// CanSummarize reports whether results contain a reading TafsirSummary can summarize.
func (e *Engine) CanSummarize(results []parser.ParseResult) bool {
	return e.tafsir != nil && firstSurahReading(results) != nil
}

// firstSurahReading returns the first surah-based reading with ayah info.
func firstSurahReading(results []parser.ParseResult) *parser.ParseResult {
	for i, r := range results {
		if r.ReportType == "surah" && r.SurahName != "" && r.StartAyah > 0 && parser.FindSurahNumber(r.SurahName) > 0 {
			return &results[i]
		}
	}
	return nil
}

// TafsirSummary builds a tafsir summary message for the first surah-based
// reading in results. It returns "" when nothing can be summarized.
func (e *Engine) TafsirSummary(ctx context.Context, results []parser.ParseResult) (string, error) {
	if e.tafsir == nil {
		return "", nil
	}
	r := firstSurahReading(results)
	if r == nil {
		return "", nil
	}
	surahNum := parser.FindSurahNumber(r.SurahName)

	var summary string
	var err error
	ayahLabel := fmt.Sprintf("%d", r.StartAyah)
	if r.EndAyah > r.StartAyah {
		summary, err = e.tafsir.SummarizeRange(ctx, surahNum, r.StartAyah, r.EndAyah)
		ayahLabel = fmt.Sprintf("%d-%d", r.StartAyah, r.EndAyah)
	} else {
		summary, err = e.tafsir.Summarize(ctx, surahNum, r.StartAyah)
	}
	if err != nil {
		return "", err
	}
	if summary == "" {
		return "", nil
	}
	return fmt.Sprintf("📜 *Ringkasan Tafsir* (QS. %s:%s)\n%s", r.SurahName, ayahLabel, summary), nil
}

func (e *Engine) generateProgressBar(current, target int) string {
	if target <= 0 {
		return "[░░░░░░░░░░] 0%"
	}
	percent := (current * 100) / target
	if percent > 100 {
		percent = 100
	}

	filled := percent / 10
	bar := ""
	for i := 0; i < 10; i++ {
		if i < filled {
			bar += "▓"
		} else {
			bar += "░"
		}
	}
	return fmt.Sprintf("[%s] %d%%", bar, percent)
}
