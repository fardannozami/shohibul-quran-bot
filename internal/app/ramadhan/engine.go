// Package ramadhan berisi logika persiapan Ramadhan: countdown, masa
// pemanasan pra-Ramadhan, checklist persiapan harian, dan pesan milestone.
package ramadhan

import (
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultWarmupDays adalah lama masa pemanasan sebelum Ramadhan (≈ bulan Rajab & Sya'ban).
const DefaultWarmupDays = 60

// CountdownHorizon: countdown dan checklist mulai tampil H-100.
const CountdownHorizon = 100

// StartDate mengembalikan tanggal 1 Ramadhan dari ENV RAMADHAN_DATE (YYYY-MM-DD)
// atau default 1 Ramadhan 1448 H ≈ 8 Februari 2027.
func StartDate() time.Time {
	if v := strings.TrimSpace(os.Getenv("RAMADHAN_DATE")); v != "" {
		if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
			return t
		}
		log.Printf("Invalid RAMADHAN_DATE %q, using default", v)
	}
	return time.Date(2027, 2, 8, 0, 0, 0, 0, time.Local)
}

// WarmupDays mengembalikan lama masa pemanasan dari ENV RAMADHAN_WARMUP_DAYS.
func WarmupDays() int {
	if v := strings.TrimSpace(os.Getenv("RAMADHAN_WARMUP_DAYS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
		log.Printf("Invalid RAMADHAN_WARMUP_DAYS %q, using default", v)
	}
	return DefaultWarmupDays
}

// DaysUntil mengembalikan selisih hari kalender dari now ke start
// (positif = sebelum Ramadhan, 0 = hari pertama, negatif = sudah lewat).
func DaysUntil(start, now time.Time) int {
	startDay := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, now.Location())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	// Round to absorb DST/zone offsets so the result is a whole day count.
	return int(math.Round(startDay.Sub(today).Hours() / 24))
}

// WarmupStart mengembalikan tanggal hari pertama masa pemanasan.
func WarmupStart(start time.Time, warmupDays int) time.Time {
	return start.AddDate(0, 0, -warmupDays)
}

// InWarmup melaporkan apakah now berada di masa pemanasan (H-warmupDays s.d. H-1).
func InWarmup(start, now time.Time, warmupDays int) bool {
	d := DaysUntil(start, now)
	return d >= 1 && d <= warmupDays
}

// WarmupElapsed mengembalikan jumlah hari pemanasan yang sudah berjalan
// (termasuk hari ini), dibatasi 0..warmupDays.
func WarmupElapsed(start, now time.Time, warmupDays int) int {
	n := warmupDays - DaysUntil(start, now) + 1
	if n < 0 {
		return 0
	}
	if n > warmupDays {
		return warmupDays
	}
	return n
}

// BadgeMinActiveDays adalah jumlah hari aktif minimal (80%) di masa pemanasan
// untuk meraih badge Siap Ramadhan.
func BadgeMinActiveDays(warmupDays int) int {
	return int(math.Ceil(float64(warmupDays) * 0.8))
}

// CountdownLine mengembalikan baris countdown / "hari ke-N" untuk pesan pagi,
// atau "" bila Ramadhan masih lebih dari 100 hari lagi atau sudah selesai.
func CountdownLine(start, now time.Time) string {
	days := DaysUntil(start, now)

	switch {
	case days > CountdownHorizon:
		return ""
	case days > 1:
		return fmt.Sprintf("🌙 Insya Allah Ramadhan tinggal *%d hari lagi*. Yuk persiapkan diri!", days)
	case days == 1:
		return "🌙 Insya Allah *besok* hari pertama Ramadhan. Marhaban ya Ramadhan!"
	case days == 0:
		return "🌙 *Ramadhan Mubarak!* Hari ini hari pertama Ramadhan."
	case -days+1 <= 30:
		return fmt.Sprintf("🌙 *Ramadhan hari ke-%d* — semoga puasa dan tilawah kita diterima.", -days+1)
	default:
		return ""
	}
}

// Tips adalah checklist persiapan menyambut Ramadhan.
var Tips = []string{
	"Lunasi *qadha puasa* Ramadhan lalu sebelum Ramadhan datang. Aisyah RA biasa mengqadha puasanya di bulan Sya'ban. (HR. Bukhari & Muslim)",
	"Latihan puasa sunnah *Senin-Kamis* agar badan terbiasa saat Ramadhan.",
	"Perbanyak puasa di bulan *Sya'ban*, Rasulullah SAW paling banyak berpuasa sunnah di bulan ini. (HR. Bukhari & Muslim)",
	"Tentukan *target khatam* Ramadhan: 1x khatam ≈ 20 halaman (1 juz) per hari.",
	"Mulai biasakan tilawah *setelah shalat fardhu*, 4 halaman tiap shalat = 1 juz sehari.",
	"Perbaiki bacaan dan *tajwid*, setor bacaan ke guru atau teman yang lebih paham.",
	"Perbanyak doa: *Allahumma ballighna Ramadhan* — Ya Allah, sampaikan kami ke bulan Ramadhan.",
	"Pelajari kembali *fiqih puasa*: rukun, pembatal, dan hal-hal yang dimakruhkan.",
	"Susun *rencana sedekah dan zakat* agar Ramadhan jadi bulan paling dermawan.",
	"Mulai atur *jadwal tidur* agar kuat bangun sahur dan tetap segar untuk tarawih.",
	"Kurangi waktu *gadget dan medsos*, alihkan untuk tilawah dan dzikir.",
	"Bersihkan hati: *saling memaafkan* dan sambung kembali silaturahim yang renggang.",
	"Biasakan *shalat malam* walau 2 rakaat sebagai pemanasan qiyamul lail.",
	"Rencanakan *i'tikaf* di 10 malam terakhir, atur cuti atau jadwal dari sekarang.",
	"Tuliskan *target ibadah Ramadhan* (tilawah, shalat, sedekah, kajian) lalu tempel di tempat yang sering terlihat.",
	"Ajak keluarga ikut bersiap: buat *target tilawah bersama* dan jadwal tarawih keluarga.",
}

// TipOfDay mengembalikan tips persiapan hari ini secara bergiliran (deterministik).
func TipOfDay(now time.Time) string {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
	return Tips[int(day%int64(len(Tips)))]
}

// ChecklistMessage mengembalikan seluruh checklist persiapan sebagai daftar bernomor.
func ChecklistMessage(start, now time.Time) string {
	var b strings.Builder
	b.WriteString("✅ *CHECKLIST PERSIAPAN RAMADHAN* ✅\n")
	if line := CountdownLine(start, now); line != "" {
		b.WriteString("\n" + line + "\n")
	}
	b.WriteString("\n")
	for i, tip := range Tips {
		fmt.Fprintf(&b, "%d. %s\n\n", i+1, tip)
	}
	b.WriteString("Cek tantangan tilawah pemanasan dengan `#pemanasan`.\nSemoga Allah sampaikan kita ke Ramadhan dalam keadaan terbaik 🤲")
	return b.String()
}

// MilestoneMessage mengembalikan pesan khusus untuk H-60, H-30, H-10, dan H-1,
// atau "" untuk hari lainnya.
func MilestoneMessage(days int) string {
	switch days {
	case 60:
		return "🌙 *H-60 MENUJU RAMADHAN!* 🌙\n" +
			"Dua bulan lagi tamu agung itu datang. Ini waktu terbaik untuk mulai membiasakan diri: " +
			"tilawah harian, puasa sunnah, dan melunasi hutang puasa. Yuk mulai dari sekarang, sedikit tapi rutin!"
	case 30:
		return "🌙 *H-30 MENUJU RAMADHAN!* 🌙\n" +
			"Sebulan lagi, Insya Allah! Saatnya tancap gas: naikkan target tilawah, latih bangun malam, " +
			"dan rapikan niat. Siapa yang bersiap, dialah yang akan menikmati Ramadhan. 💪"
	case 10:
		return "🌙 *H-10 MENUJU RAMADHAN!* 🌙\n" +
			"Tinggal 10 hari lagi! Pastikan qadha puasa sudah lunas, target khatam sudah ditulis, " +
			"dan hati sudah dibersihkan dengan saling memaafkan. Allahumma ballighna Ramadhan 🤲"
	case 1:
		return "🌙 *BESOK RAMADHAN, INSYA ALLAH!* 🌙\n" +
			"Marhaban ya Ramadhan! Mohon maaf lahir dan batin. Siapkan niat puasa, sahur, dan target tilawah. " +
			"Semoga Allah terima seluruh amal kita dan jadikan Ramadhan ini yang terbaik. 🤲"
	default:
		return ""
	}
}

// WarmupAnnouncement mengembalikan pengumuman dimulainya tantangan pemanasan.
func WarmupAnnouncement(warmupDays int) string {
	return fmt.Sprintf("🌱 *TANTANGAN PEMANASAN RAMADHAN DIMULAI!* 🌱\n"+
		"Selama %d hari ke depan, yuk istiqamah tilawah setiap hari. "+
		"Yang aktif minimal %d hari akan meraih badge *🌱 Siap Ramadhan*.\n"+
		"Cek klasemen dengan `#pemanasan`.", warmupDays, BadgeMinActiveDays(warmupDays))
}
