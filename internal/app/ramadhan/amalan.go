package ramadhan

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

// RajabStart mengembalikan tanggal 1 Rajab dari ENV RAJAB_DATE (YYYY-MM-DD)
// atau default 1 Rajab 1448 H = 10 Desember 2026 (KHGT Muhammadiyah).
func RajabStart() time.Time {
	return dateFromEnv("RAJAB_DATE", time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local))
}

// SyabanStart mengembalikan tanggal 1 Sya'ban dari ENV SYABAN_DATE (YYYY-MM-DD)
// atau default 1 Sya'ban 1448 H = 9 Januari 2027 (KHGT Muhammadiyah).
func SyabanStart() time.Time {
	return dateFromEnv("SYABAN_DATE", time.Date(2027, 1, 9, 0, 0, 0, 0, time.Local))
}

func dateFromEnv(key string, def time.Time) time.Time {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
			return t
		}
		log.Printf("Invalid %s %q, using default", key, v)
	}
	return def
}

// AmalanRajab adalah amalan yang bisa dikerjakan di bulan Rajab sebagai
// pemanasan menuju Ramadhan.
var AmalanRajab = []string{
	"*Jaga diri dari maksiat dan kezaliman.* Rajab termasuk empat bulan haram: \"...maka janganlah kamu menzalimi dirimu dalam (bulan yang empat) itu.\" (QS. At-Taubah: 36)",
	"*Perbanyak istighfar dan taubat.* Bersihkan catatan amal sebelum memasuki Ramadhan, minimal 100x istighfar sehari seperti kebiasaan Rasulullah SAW. (HR. Muslim)",
	"*Latihan puasa sunnah* Senin-Kamis atau Ayyamul Bidh (13, 14, 15 Hijriah) agar badan terbiasa saat Ramadhan.",
	"*Tetapkan target tilawah harian* lalu naikkan bertahap, misalnya mulai 5 halaman sehari dan tambah tiap pekan.",
	"*Biasakan shalat malam* walau 2 rakaat dan witir sebelum tidur sebagai pemanasan qiyamul lail.",
	"*Rutinkan sedekah walau kecil.* \"Amalan yang paling dicintai Allah adalah yang kontinu walaupun sedikit.\" (HR. Bukhari & Muslim)",
	"*Lunasi qadha puasa* Ramadhan lalu dari sekarang, jangan menunggu akhir Sya'ban.",
	"*Rutinkan dzikir pagi dan petang* agar hati lebih siap menyambut Ramadhan.",
	"*Jaga shalat fardhu di awal waktu* beserta shalat sunnah rawatibnya.",
	"*Pelajari kembali fiqih puasa:* rukun, syarat, pembatal, dan hal yang dimakruhkan.",
	"*Perbaiki hubungan dengan sesama:* minta maaf, memaafkan, dan sambung silaturahim yang renggang.",
	"*Perbanyak doa* agar Allah sampaikan kita ke Ramadhan dalam keadaan sehat dan iman terbaik.",
}

// AmalanSyaban adalah amalan yang bisa dikerjakan di bulan Sya'ban.
var AmalanSyaban = []string{
	"*Perbanyak puasa sunnah.* Aisyah RA: \"Aku tidak pernah melihat Rasulullah SAW lebih banyak berpuasa (sunnah) dalam sebulan melebihi bulan Sya'ban.\" (HR. Bukhari & Muslim)",
	"*Perbaiki amal.* Sya'ban adalah bulan diangkatnya amal kepada Allah, dan Rasulullah SAW senang amalnya diangkat saat beliau berpuasa. (HR. An-Nasa'i)",
	"*Segera tuntaskan qadha puasa.* Aisyah RA biasa mengqadha puasa Ramadhan di bulan Sya'ban. (HR. Bukhari & Muslim)",
	"*Naikkan target tilawah.* Para salaf menyebut Sya'ban sebagai bulannya para pembaca Al-Qur'an. Latih 1 juz sehari dari sekarang.",
	"*Latih qiyamul lail* lebih panjang, tambah rakaat atau panjangkan bacaan agar kuat tarawih sebulan penuh.",
	"*Tulis target ibadah Ramadhan:* khatam berapa kali, sedekah harian, kajian, dan i'tikaf.",
	"*Bersihkan hati dari dengki dan permusuhan.* Damaikan yang berselisih agar amal tidak tertahan.",
	"*Susun rencana sedekah dan zakat* agar Ramadhan jadi bulan paling dermawan.",
	"*Atur jadwal tidur dan kurangi gadget* agar kuat sahur dan waktu Ramadhan tidak habis di medsos.",
	"*Ajak keluarga bersiap:* buat target tilawah bersama dan jadwal tarawih keluarga.",
}

// hijriDay menentukan bulan (Rajab/Sya'ban) dan tanggal Hijriah untuk date.
// ok bernilai false bila date di luar Rajab–Sya'ban.
func hijriDay(date time.Time) (month string, day int, ok bool) {
	ramadhanStart := StartDate()
	switch syaban := SyabanStart(); {
	case DaysUntil(ramadhanStart, date) <= 0:
		return "", 0, false
	case DaysUntil(syaban, date) <= 0:
		return "Sya'ban", -DaysUntil(syaban, date) + 1, true
	case DaysUntil(RajabStart(), date) <= 0:
		return "Rajab", -DaysUntil(RajabStart(), date) + 1, true
	default:
		return "", 0, false
	}
}

// EveningAmalan mengembalikan pengingat amalan pukul 19:00. Karena hari
// Hijriah berganti saat maghrib, pesan pada tanggal Masehi D membahas malam
// dan hari D+1. Pesan dikirim dari malam 1 Rajab s.d. malam 1 Ramadhan;
// di luar rentang itu mengembalikan "".
func EveningAmalan(now time.Time) string {
	tomorrow := now.AddDate(0, 0, 1)
	daysToRamadhan := DaysUntil(StartDate(), tomorrow)

	if daysToRamadhan == 0 {
		return "🌙 *MALAM 1 RAMADHAN* 🌙\n\n" +
			"Marhaban ya Ramadhan! Malam ini kita mulai shalat *tarawih* pertama.\n\n" +
			"✅ Pasang niat puasa untuk besok\n" +
			"✅ Siapkan dan jangan lewatkan *sahur*, karena di dalamnya ada keberkahan (HR. Bukhari & Muslim)\n" +
			"✅ Mulai target tilawah Ramadhan sejak malam ini\n\n" +
			"Semoga Allah terima puasa, shalat, dan tilawah kita. 🤲"
	}

	month, day, ok := hijriDay(tomorrow)
	if !ok {
		return ""
	}

	list := AmalanRajab
	if month == "Sya'ban" {
		list = AmalanSyaban
	}

	var b strings.Builder
	fmt.Fprintf(&b, "🌙 *Malam %d %s* 🌙\n", day, month)

	switch {
	case day == 1 && month == "Rajab":
		b.WriteString("\nAlhamdulillah, kita memasuki bulan *Rajab*, salah satu dari empat bulan haram (QS. At-Taubah: 36). " +
			"Rajab dan Sya'ban adalah masa terbaik untuk memanaskan ibadah sebelum Ramadhan. " +
			"Setiap malam pukul 19:00 akan ada pengingat amalan yang bisa kita kerjakan. Yuk mulai dari malam ini!\n")
	case day == 1:
		b.WriteString("\nAlhamdulillah, kita memasuki bulan *Sya'ban*, bulan yang sering dilalaikan manusia antara Rajab dan Ramadhan (HR. An-Nasa'i). " +
			"Saatnya tancap gas persiapan Ramadhan!\n")
	}

	fmt.Fprintf(&b, "\n✨ *Amalan hari ini*\n%s\n", list[(day-1)%len(list)])

	if reminder := fastingReminder(tomorrow, day, daysToRamadhan); reminder != "" {
		b.WriteString("\n" + reminder + "\n")
	}

	fmt.Fprintf(&b, "\n⏳ Insya Allah Ramadhan tinggal *%d hari lagi*.\nAllahumma ballighna Ramadhan 🤲", daysToRamadhan)
	return b.String()
}

// fastingReminder mengingatkan puasa sunnah untuk besok (Ayyamul Bidh atau
// Senin-Kamis). Menjelang Ramadhan diganti larangan mendahului Ramadhan.
func fastingReminder(tomorrow time.Time, hijriDay, daysToRamadhan int) string {
	if daysToRamadhan <= 2 {
		return "⚠️ Jangan mendahului Ramadhan dengan puasa sehari atau dua hari sebelumnya, kecuali yang sudah terbiasa puasa (misalnya Senin-Kamis) atau qadha. (HR. Bukhari & Muslim)"
	}

	var reasons []string
	if hijriDay >= 13 && hijriDay <= 15 {
		reasons = append(reasons, fmt.Sprintf("*Ayyamul Bidh* (tanggal %d)", hijriDay))
	}
	switch tomorrow.Weekday() {
	case time.Monday:
		reasons = append(reasons, "*Senin*")
	case time.Thursday:
		reasons = append(reasons, "*Kamis*")
	}
	if len(reasons) == 0 {
		return ""
	}
	return "🍽️ Besok bisa *puasa sunnah* " + strings.Join(reasons, " sekaligus ") + ". Jangan lupa niat dan sahur ya!"
}
