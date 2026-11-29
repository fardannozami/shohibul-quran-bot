package usecase

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/fardannozami/shohibul-quran-bot/internal/app/gamification"
	"github.com/fardannozami/shohibul-quran-bot/internal/app/motivation"
	"github.com/fardannozami/shohibul-quran-bot/internal/app/ramadhan"
	"github.com/fardannozami/shohibul-quran-bot/internal/domain"
	"github.com/fardannozami/shohibul-quran-bot/internal/parser"
)

// DMSender sends a personal message to a chat JID that previously opted in.
type DMSender func(ctx context.Context, chatJID, text string) error

type HandleMessageUsecase struct {
	repo       domain.BotRepository
	parser     *parser.ReportParser
	gameEngine *gamification.Engine
	motEngine  *motivation.Engine
	sendDM     DMSender
}

func NewHandleMessageUsecase(repo domain.BotRepository, parser *parser.ReportParser, gameEngine *gamification.Engine, motEngine *motivation.Engine) *HandleMessageUsecase {
	return &HandleMessageUsecase{
		repo:       repo,
		parser:     parser,
		gameEngine: gameEngine,
		motEngine:  motEngine,
	}
}

// SetDMSender enables delivering tafsir summaries via personal chat to users
// who opted in with #aktif.
func (uc *HandleMessageUsecase) SetDMSender(send DMSender) {
	uc.sendDM = send
}

func (uc *HandleMessageUsecase) Execute(ctx context.Context, userID, name, message string, groupID string) (string, error) {
	msg := strings.ToLower(strings.TrimSpace(message))

	// 1. Check if it's a report (contains alhamdulillah)
	results := uc.parser.Parse(msg)
	if len(results) > 0 {
		resp, err := uc.gameEngine.ProcessReports(ctx, userID, name, results, message, groupID)
		if err != nil {
			return "", err
		}
		return resp + uc.tafsirFollowUp(ctx, userID, results), nil
	}

	// 2. Handle simple commands (support both # and ! prefix)
	if strings.Contains(msg, "#leaderboard") || strings.Contains(msg, "!leaderboard") {
		return uc.handleLeaderboard(ctx, groupID)
	}
	if strings.Contains(msg, "#mystats") || strings.Contains(msg, "!stats") {
		return uc.handleMyStats(ctx, userID, name, groupID)
	}
	if strings.Contains(msg, "#achievements") || strings.Contains(msg, "!achievements") {
		return uc.handleAchievements(ctx)
	}
	if (strings.HasPrefix(msg, "#settarget") || strings.HasPrefix(msg, "!settarget")) && len(msg) > 10 {
		return uc.handleSetTarget(ctx, userID, name, groupID, message)
	}
	if strings.Contains(msg, "!target") {
		return uc.handleTarget(ctx, groupID)
	}
	if strings.HasPrefix(msg, "#tafsir") || strings.HasPrefix(msg, "!tafsir") {
		return uc.handleTafsir(ctx, userID, groupID, msg[len("#tafsir"):])
	}
	if strings.Contains(msg, "!ayat") {
		return "📖 *Ayat Qur'an*\n\n" + uc.motEngine.GetRandomAyat(), nil
	}
	if strings.Contains(msg, "!hadith") || strings.Contains(msg, "!hadist") {
		return "🌙 *Hadist*\n\n" + uc.motEngine.GetRandomHadith(), nil
	}

	if strings.Contains(msg, "#persiapan") || strings.Contains(msg, "!persiapan") {
		return ramadhan.ChecklistMessage(ramadhan.StartDate(), time.Now()), nil
	}
	if strings.Contains(msg, "#pemanasan") || strings.Contains(msg, "!pemanasan") {
		return uc.handleWarmupLeaderboard(ctx, groupID, time.Now())
	}

	if strings.Contains(msg, "!cara") || strings.Contains(msg, "#cara") {
		return uc.handleHelp(), nil
	}

	return "", nil
}

// handleWarmupLeaderboard shows the pre-Ramadhan warm-up challenge standings:
// pages read and active days per member since the warm-up began.
func (uc *HandleMessageUsecase) handleWarmupLeaderboard(ctx context.Context, groupID string, now time.Time) (string, error) {
	start := ramadhan.StartDate()
	warmupDays := ramadhan.WarmupDays()
	warmupStart := ramadhan.WarmupStart(start, warmupDays)
	minDays := ramadhan.BadgeMinActiveDays(warmupDays)

	daysLeft := ramadhan.DaysUntil(start, now)
	if daysLeft > warmupDays {
		return fmt.Sprintf("🌱 *TANTANGAN PEMANASAN RAMADHAN* 🌱\n\n"+
			"Insya Allah pemanasan dimulai *%s* (%d hari lagi) dan berlangsung %d hari sampai Ramadhan.\n"+
			"Yang aktif tilawah minimal %d hari akan meraih badge *🌱 Siap Ramadhan*.\n\n"+
			"Sambil menunggu, yuk cek `#persiapan` untuk checklist menyambut Ramadhan 🤲",
			formatIndonesianDate(warmupStart), daysLeft-warmupDays, warmupDays, minDays), nil
	}

	end := now
	if daysLeft < 1 {
		end = start.AddDate(0, 0, -1)
	}
	elapsed := ramadhan.WarmupElapsed(start, now, warmupDays)

	summaries, err := uc.repo.GetReadingSummaryInRange(ctx, warmupStart, end, groupID)
	if err != nil {
		return "", err
	}

	resp := "🌱 *KLASEMEN PEMANASAN RAMADHAN* 🌱\n"
	resp += fmt.Sprintf("Hari ke-%d dari %d\n", elapsed, warmupDays)
	resp += "━━━━━━━━━━━━━━━\n\n"

	if len(summaries) == 0 {
		resp += "Belum ada laporan di masa pemanasan. Yuk jadi yang pertama! 📖\n\n"
	} else {
		names := map[string]string{}
		if users, err := uc.repo.GetAllUsers(ctx, groupID); err == nil {
			for _, u := range users {
				names[u.ID] = u.Name
			}
		}
		medals := []string{"🥇", "🥈", "🥉"}
		for i, s := range summaries {
			if i >= 10 {
				break
			}
			medal := fmt.Sprintf("%d.", i+1)
			if i < 3 {
				medal = medals[i]
			}
			name := names[s.UserID]
			if name == "" {
				name = s.UserID
			}
			resp += fmt.Sprintf("%s *%s*\n    %d halaman  •  %d/%d hari aktif\n\n", medal, name, s.Pages, s.ActiveDays, elapsed)
		}
	}

	resp += "━━━━━━━━━━━━━━━\n"
	resp += fmt.Sprintf("Aktif minimal %d hari = badge *🌱 Siap Ramadhan*\n", minDays)
	resp += "Allahumma ballighna Ramadhan 🤲"
	return resp, nil
}

var indonesianMonths = [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func formatIndonesianDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), indonesianMonths[t.Month()-1], t.Year())
}

func (uc *HandleMessageUsecase) handleHelp() string {
	resp := "📖 *CARA PENGGUNAAN BOT SHOHIBUL QUR'AN* 📖\n\n"
	resp += "📌 *Cara Laporan Bacaan:*\n"
	resp += "Cukup kirim pesan mengandung kata \"Alhamdulillah\".\n"
	resp += "Contoh Format:\n"
	resp += "- *Halaman/Lembar*: `Alhamdulillah 5 halaman` atau `Alhamdulillah 2 lembar`\n"
	resp += "- *Juz*: `Alhamdulillah 1 juz` atau `Alhamdulillah juz 30`\n"
	resp += "- *Single Surah*: `Alhamdulillah Al-Fatihah`\n"
	resp += "- *Surah & Ayat*: `Alhamdulillah Al-Baqarah 1-5`\n"
	resp += "- *Multiple Surah*: `Alhamdulillah Al-Ashr, Al-Ikhlas, An-Nas`\n"
	resp += "- *Surah Range*: `Alhamdulillah Al-Ashr sampai An-Nas`\n"
	resp += "- *Lacak Waktu/Durasi*: Tambahkan waktu bacaan (menit/jam), misal: `Alhamdulillah 5 halaman, 16 menit` atau `Alhamdulillah juz 30 selama 1 jam`\n\n"
	resp += "🎯 *Cara Atur Target Harian:*\n"
	resp += "Gunakan perintah `!settarget` diikuti jumlah dan satuan (`juz`, `halaman`, atau `lembar`).\n"
	resp += "Contoh:\n"
	resp += "- `!settarget 1 juz`\n"
	resp += "- `!settarget 10 halaman`\n"
	resp += "- `!settarget 2 lembar`\n"
	resp += "- `!settarget 0` (untuk menghapus target)\n\n"
	resp += "📊 *Perintah Lain:*\n"
	resp += "- `!stats` atau `#mystats`: Lihat statistik dan *progress targetmu*\n"
	resp += "- `!leaderboard`: Lihat peringkat 10 besar\n"
	resp += "- `!target`: Lihat progress target komunitas\n"
	resp += "- `#tafsir`: Ringkasan tafsir dari laporan terakhirmu, atau `#tafsir Al-Mulk 1-5`\n"
	resp += "- Chat pribadi bot & ketik `#aktif`: tafsir dikirim via DM, bukan di grup\n"
	resp += "- Chat pribadi bot & ketik `#pengingat`: pengingat baca Qur'an personal setiap hari\n"
	resp += "- `#persiapan`: Checklist persiapan menyambut Ramadhan\n"
	resp += "- `#pemanasan`: Klasemen tantangan pemanasan pra-Ramadhan\n"
	resp += "- `!achievements`: Daftar pencapaian yang bisa diraih\n"
	resp += "- `!cara`: Lihat bantuan ini lagi\n\n"
	resp += "Semoga bermanfaat! Barakallahu fiikum. 🤍"
	return resp
}

// ExecuteDM handles a personal chat sent to the bot. DMs are only ever sent
// to users who opted in here first, to keep the bot number from being flagged
// as spam.
func (uc *HandleMessageUsecase) ExecuteDM(ctx context.Context, userID, name, message, chatJID string) (string, error) {
	msg := strings.ToLower(strings.TrimSpace(message))

	switch msg {
	case "#aktif", "!aktif", "aktif":
		if err := uc.repo.SetDMSubscription(ctx, userID, chatJID); err != nil {
			return "", err
		}
		return fmt.Sprintf("✅ Ahlan %s, DM sudah aktif.\n\nMulai sekarang ringkasan tafsir dari laporan bacaanmu di grup akan dikirim ke sini, jadi grup tetap rapi.\n\nMau diingatkan baca Qur'an tiap hari? Ketik *#pengingat*.\nKetik *#stop* kapan saja untuk menonaktifkan.", name), nil
	case "#pengingat", "!pengingat", "pengingat", "#reminder", "!reminder":
		if err := uc.repo.SetReadingReminder(ctx, userID, chatJID); err != nil {
			return "", err
		}
		return fmt.Sprintf("🔔 Ahlan %s, pengingat baca Qur'an personal sudah aktif.\n\nInsyaAllah bot akan mengingatkanmu sekali sehari di jam acak antara 07.00–18.00. Kalau hari itu kamu sudah lapor bacaan di grup, pengingat tidak dikirim.\n\nKetik *#stoppengingat* untuk menonaktifkan.", name), nil
	case "#stoppengingat", "!stoppengingat", "stop pengingat", "#stopreminder", "!stopreminder":
		if err := uc.repo.DeleteReadingReminder(ctx, userID); err != nil {
			return "", err
		}
		return "✅ Pengingat baca Qur'an personal dinonaktifkan.\nKetik *#pengingat* untuk mengaktifkan kembali.", nil
	case "#stop", "!stop", "stop":
		if err := uc.repo.DeleteDMSubscription(ctx, userID); err != nil {
			return "", err
		}
		if err := uc.repo.DeleteReadingReminder(ctx, userID); err != nil {
			return "", err
		}
		return "✅ DM dan pengingat personal dinonaktifkan. Bot tidak akan mengirim pesan pribadi lagi.\nKetik *#aktif* atau *#pengingat* untuk mengaktifkan kembali.", nil
	}

	if strings.HasPrefix(msg, "#tafsir") || strings.HasPrefix(msg, "!tafsir") {
		return uc.handleTafsir(ctx, userID, "", msg[len("#tafsir"):])
	}

	// Pesan lain dari user yang sudah aktif tidak perlu dibalas.
	if chat, _ := uc.repo.GetDMSubscription(ctx, userID); chat != "" {
		return "", nil
	}
	if rr, _ := uc.repo.GetReadingReminder(ctx, userID); rr != nil {
		return "", nil
	}
	return "🤖 *Shohibul Qur'an Bot*\n\nPerintah di chat ini:\n- `#pengingat`: pengingat baca Qur'an personal setiap hari\n- `#aktif`: ringkasan tafsir dari laporan bacaanmu di grup dikirim ke chat ini\n- `#tafsir Al-Mulk 1-5`: ringkasan tafsir ayat tertentu\n- `#stoppengingat`: matikan pengingat personal\n- `#stop`: nonaktifkan semua pesan pribadi", nil
}

// tafsirFollowUp returns the line appended to a report reply: tafsir goes to
// DM for opted-in users, everyone else gets a hint.
func (uc *HandleMessageUsecase) tafsirFollowUp(ctx context.Context, userID string, results []parser.ParseResult) string {
	if !uc.gameEngine.CanSummarize(results) {
		return ""
	}
	if chat := uc.dmChat(ctx, userID); chat != "" {
		uc.sendTafsirDM(chat, results)
		return "\n📩 Ringkasan tafsir dikirim via DM."
	}
	return "\n📜 Ketik *#tafsir* untuk ringkasan tafsir. Mau otomatis via DM? Chat bot ini & ketik *#aktif*."
}

// dmChat returns the user's DM chat JID if they opted in and DM is available.
func (uc *HandleMessageUsecase) dmChat(ctx context.Context, userID string) string {
	if uc.sendDM == nil {
		return ""
	}
	chat, err := uc.repo.GetDMSubscription(ctx, userID)
	if err != nil {
		return ""
	}
	return chat
}

// sendTafsirDM summarizes in the background (AI calls can be slow) and DMs it.
func (uc *HandleMessageUsecase) sendTafsirDM(chatJID string, results []parser.ParseResult) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		summary, err := uc.gameEngine.TafsirSummary(ctx, results)
		if err != nil || summary == "" {
			log.Printf("Failed to build tafsir for DM %s: %v", chatJID, err)
			return
		}
		if err := uc.sendDM(ctx, chatJID, summary); err != nil {
			log.Printf("Failed to send tafsir DM to %s: %v", chatJID, err)
		}
	}()
}

const noTafsirMsg = "Afwan, belum ada bacaan surah & ayat yang bisa diringkas.\nContoh: `#tafsir Al-Mulk 1-5`, atau laporkan dulu `Alhamdulillah Al-Mulk 1-5` lalu ketik `#tafsir`."

// handleTafsir returns a tafsir summary for the given surah/ayah (e.g.
// "#tafsir al-mulk 1-5"), or for the user's latest report when no args given.
// groupID is "" when called from a DM. In a group, opted-in users get the
// summary via DM instead.
func (uc *HandleMessageUsecase) handleTafsir(ctx context.Context, userID, groupID, args string) (string, error) {
	if !uc.gameEngine.HasTafsir() {
		return "Afwan, fitur ringkasan tafsir sedang tidak aktif.", nil
	}

	var results []parser.ParseResult
	if args = strings.TrimSpace(args); args != "" {
		// Parser hanya mengenali laporan yang diawali "alhamdulillah".
		results = uc.parser.Parse("alhamdulillah " + args)
	} else {
		var latest *domain.ReportLog
		if groupID != "" {
			reports, err := uc.repo.GetReportsByUser(ctx, userID, groupID)
			if err != nil {
				return "", err
			}
			if len(reports) > 0 {
				latest = reports[0]
			}
		} else {
			var err error
			if latest, err = uc.repo.GetLatestReport(ctx, userID); err != nil {
				return "", err
			}
		}
		if latest != nil {
			results = uc.parser.Parse(strings.ToLower(latest.Message))
		}
	}

	if !uc.gameEngine.CanSummarize(results) {
		return noTafsirMsg, nil
	}

	if groupID != "" {
		if chat := uc.dmChat(ctx, userID); chat != "" {
			uc.sendTafsirDM(chat, results)
			return "📩 Ringkasan tafsir dikirim via DM.", nil
		}
	}

	summary, err := uc.gameEngine.TafsirSummary(ctx, results)
	if err != nil || summary == "" {
		return "Afwan, ringkasan tafsir belum bisa dibuat saat ini. Coba lagi nanti ya 🙏", nil
	}
	return summary, nil
}

func (uc *HandleMessageUsecase) handleTarget(ctx context.Context, groupID string) (string, error) {
	users, err := uc.repo.GetAllUsers(ctx, groupID)
	if err != nil {
		return "", err
	}
	memberCount := len(users)
	if memberCount == 0 {
		memberCount = 1 // fallback
	}

	// Target: members * 7 juz
	targetJuz := memberCount * 7
	targetPages := targetJuz * 20 // 1 juz = 20 pages

	// Calculate weekly progress (Monday to now)
	now := time.Now()
	// Monday is 1, Sunday is 0 in Time.Weekday()? No, Sunday=0, Monday=1, ... Saturday=6
	daysSinceMonday := int(now.Weekday()) - 1
	if daysSinceMonday < 0 {
		daysSinceMonday = 6 // Sunday
	}
	startOfWeek := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -daysSinceMonday)

	currentPages, err := uc.repo.GetTotalPagesInRange(ctx, startOfWeek, now, groupID)
	if err != nil {
		currentPages = 0
	}

	currentJuz := float64(currentPages) / 20.0

	resp := "🎯 *Target Komunitas Shohibul Qur'an*\n\n"
	resp += fmt.Sprintf("Anggota aktif: *%d orang*\n", memberCount)
	resp += fmt.Sprintf("Target mingguan: *%d Juz* (%d halaman) 🔥\n\n", targetJuz, targetPages)
	
	progressBar := uc.generateProgressBar(currentPages, targetPages)
	resp += fmt.Sprintf("📊 *Progress Minggu Ini:*\n%s\n", progressBar)
	resp += fmt.Sprintf("Tercapai: *%.1f Juz* (%d halaman)\n\n", currentJuz, currentPages)
	
	if currentPages >= targetPages {
		resp += "🎉 *MABRUK!* Target mingguan tercapai. Teruslah istiqomah! 🚀"
	} else {
		resp += "Semangat tilawah semuanya! Sedikit lagi target tercapai 📖✨"
	}
	
	return resp, nil
}

func (uc *HandleMessageUsecase) generateProgressBar(current, target int) string {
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


func (uc *HandleMessageUsecase) handleLeaderboard(ctx context.Context, groupID string) (string, error) {
	users, err := uc.repo.GetAllUsers(ctx, groupID)
	if err != nil {
		return "", err
	}

	sort.Slice(users, func(i, j int) bool {
		return users[i].XP > users[j].XP
	})

	if len(users) == 0 {
		return "Belum ada data anggota. Ayo mulai tilawah dan laporkan bacaan pertamamu! 📖", nil
	}

	resp := "📖 *PERINGKAT SHOHIBUL QUR'AN* 📖\n"
	resp += "━━━━━━━━━━━━━━━\n\n"

	medals := []string{"🥇", "🥈", "🥉"}
	for i, u := range users {
		if i >= 10 {
			break
		}
		medal := fmt.Sprintf("%d.", i+1)
		if i < 3 {
			medal = medals[i]
		}
		resp += fmt.Sprintf("%s *%s*\n    Level %d  •  %d XP  •  %d hari 🔥\n\n", medal, u.Name, u.Level, u.XP, u.Streak)
	}

	resp += "━━━━━━━━━━━━━━━\n"
	resp += "بارك الله فيكم\nSemoga Allah memberkahi kita semua 🤲"

	return resp, nil
}

func (uc *HandleMessageUsecase) handleMyStats(ctx context.Context, userID, name string, groupID string) (string, error) {
	user, err := uc.repo.GetUser(ctx, userID, groupID)
	if err != nil || user == nil {
		return fmt.Sprintf("Afwan %s, belum ada data tilawahmu di grup ini. Yuk mulai baca Al-Qur'an dan laporkan! 📖🤲", name), nil
	}

	badges, _ := uc.repo.GetBadgesByUser(ctx, userID, groupID)
	
	resp := fmt.Sprintf("📊 *Statistik Tilawah*\n━━━━━━━━━━━━━━━\n\n👤  *%s*\n\n", name)
	resp += fmt.Sprintf("🕌  Level: *%d*\n", user.Level)
	resp += fmt.Sprintf("⭐  Total XP: *%d*\n", user.XP)
	resp += fmt.Sprintf("🔥  Istiqomah: *%d hari*\n", user.Streak)

	if user.DailyTarget > 0 {
		now := time.Now()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		progress, _ := uc.repo.GetDailyProgress(ctx, userID, groupID, today)
		
		pagesToday := 0
		durationToday := 0
		if progress != nil {
			pagesToday = progress.Pages
			durationToday = progress.DurationMinutes
		}
		
		status := "⏳"
		if pagesToday >= user.DailyTarget {
			status = "✅"
		}
		
		progressBar := uc.generateProgressBar(pagesToday, user.DailyTarget)
		if durationToday > 0 {
			resp += fmt.Sprintf("🎯  Target: *%d hlm*\n%s %s %d/%d (⏱️ %d menit)\n", user.DailyTarget, progressBar, status, pagesToday, user.DailyTarget, durationToday)
		} else {
			resp += fmt.Sprintf("🎯  Target: *%d hlm*\n%s %s %d/%d\n", user.DailyTarget, progressBar, status, pagesToday, user.DailyTarget)
		}
	}

	if len(badges) > 0 {
		resp += "\n━━━━━━━━━━━━━━━\n"
		resp += "✨ *Pencapaian:*\n\n"
		for _, b := range badges {
			resp += fmt.Sprintf("  %s\n", b.Badge)
		}
	} else {
		resp += "\n━━━━━━━━━━━━━━━\n"
		resp += "Belum ada pencapaian.\nTerus istiqomah, insyaAllah segera didapat! 🤲"
	}

	resp += "\n━━━━━━━━━━━━━━━\n"
	resp += "Semoga Allah memudahkan tilawahmu 🤍"

	return resp, nil
}

func (uc *HandleMessageUsecase) handleAchievements(ctx context.Context) (string, error) {
	resp := "✨ *PENCAPAIAN SHOHIBUL QUR'AN* ✨\n"
	resp += "━━━━━━━━━━━━━━━\n\n"
	resp += "🕌  *Langkah Pertama*\n      Tilawah pertamamu tercatat\n\n"
	resp += "🔥  *Sahabat Qur'an*\n      Istiqomah 7 hari berturut-turut\n\n"
	resp += "🌙  *Ahlul Qur'an*\n      Istiqomah 30 hari berturut-turut\n\n"
	resp += "📖  *Khatam Juz*\n      Membaca 1 juz (20 halaman) dalam sehari\n\n"
	resp += "🌱  *Siap Ramadhan*\n      Aktif tilawah minimal 80% hari di masa pemanasan Ramadhan\n\n"
	resp += "━━━━━━━━━━━━━━━\n"
	resp += "Terus istiqomah!\nSetiap huruf yang dibaca bernilai kebaikan 🤲"

	return resp, nil
}

func (uc *HandleMessageUsecase) handleSetTarget(ctx context.Context, userID, name, groupID, message string) (string, error) {
	// message format: !settarget 1 juz OR !settarget 5 halaman OR !settarget 0
	msg := strings.TrimSpace(message)
	parts := strings.Fields(msg)
	if len(parts) < 2 {
		return "Format salah. Contoh: `!settarget 1 juz`, `!settarget 5 halaman`, `!settarget 2 lembar`, atau `!settarget 0` (untuk menghapus)", nil
	}

	valStr := parts[1]
	val, err := strconv.Atoi(valStr)
	if err != nil {
		return "Nilai target harus berupa angka. Contoh: `!settarget 20`", nil
	}

	if val < 0 {
		return "Nilai target tidak boleh negatif.", nil
	}

	pages := val
	unit := ""
	if len(parts) >= 3 {
		unit = strings.ToLower(parts[2])
	}

	if unit == "juz" {
		pages = val * 20
	} else if unit == "halaman" || unit == "hal" || unit == "hlm" || unit == "" {
		pages = val
	} else if unit == "lembar" || unit == "lbr" {
		pages = val * 2
	} else {
		return "Satuan tidak dikenal. Gunakan `juz`, `halaman`, atau `lembar`.", nil
	}

	user, err := uc.repo.GetUser(ctx, userID, groupID)
	if err != nil {
		return "", err
	}

	if user == nil {
		user = &domain.User{
			ID:          userID,
			GroupID:     groupID,
			Phone:       uc.repo.ResolveLIDToPhone(ctx, userID),
			Name:        name,
			XP:          0,
			Level:       1,
			Streak:      0,
			JoinedAt:    time.Now(),
			DailyTarget: pages,
		}
		if err := uc.repo.CreateUser(ctx, user); err != nil {
			return "", err
		}
	} else {
		user.DailyTarget = pages
		if err := uc.repo.UpdateUser(ctx, user); err != nil {
			return "", err
		}
	}

	if pages == 0 {
		return fmt.Sprintf("✅ *%s*, target harianmu telah dihapus.", name), nil
	}

	targetDesc := fmt.Sprintf("%d halaman", pages)
	if unit == "juz" {
		targetDesc = fmt.Sprintf("%d Juz (%d halaman)", val, pages)
	} else if unit == "lembar" || unit == "lbr" {
		targetDesc = fmt.Sprintf("%d lembar (%d halaman)", val, pages)
	}

	return fmt.Sprintf("✅ *%s*, target harianmu berhasil diatur: *%s*.\n\nSemoga Allah memudahkan tilawahmu! 🤲", name, targetDesc), nil
}
