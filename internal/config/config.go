package config

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                string
	SQLitePath          string
	SupabaseURL         string
	SupabaseKey         string
	GeminiAPIKey        string
	GeminiModel         string
	GeminiFallbackModel string
	GroupIDs            []string
	BotPhone            string
	ReplyDelayMinMs     int  // Minimum delay before reply (milliseconds)
	ReplyDelayMaxMs     int  // Maximum delay before reply (milliseconds), 0 = use min as fixed
	ShowTyping          bool // Show typing indicator during delay
	// DisabledNotifs holds scheduled notification slots turned off via
	// DISABLED_NOTIFS (comma separated: pagi, pengingat, amalan, malam, personal).
	DisabledNotifs map[string]bool
}

func Load() Config {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using defaults/environment variables")
	}

	sqlitePath := getenv("SQLITE_PATH", "./data/whatsapp.db")
	supabaseURL := getenv("SUPABASE_URL", "")
	supabaseKey := getenv("SUPABASE_KEY", "")
	geminiAPIKey := getenv("GEMINI_API_KEY", "")
	geminiModel := getenv("GEMINI_MODEL", "gemini-3.5-flash-lite")
	geminiFallbackModel := getenv("GEMINI_FALLBACK_MODEL", "gemini-flash-lite-latest")
	groupIDRaw := getenv("GROUP_ID", "")
	var groupIDs []string
	if groupIDRaw != "" {
		parts := strings.Split(groupIDRaw, ",")
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				groupIDs = append(groupIDs, trimmed)
			}
		}
	}
	botPhone := getenv("BOT_PHONE", "")
	replyDelayMinMs := getenvInt("REPLY_DELAY_MIN_MS", 0)
	replyDelayMaxMs := getenvInt("REPLY_DELAY_MAX_MS", 0)
	showTyping := getenvBool("SHOW_TYPING", false)
	disabledNotifs := map[string]bool{}
	for _, p := range strings.Split(getenv("DISABLED_NOTIFS", ""), ",") {
		if trimmed := strings.ToLower(strings.TrimSpace(p)); trimmed != "" {
			disabledNotifs[trimmed] = true
		}
	}

	return Config{
		SQLitePath:          sqlitePath,
		SupabaseURL:         supabaseURL,
		SupabaseKey:         supabaseKey,
		GeminiAPIKey:        geminiAPIKey,
		GeminiModel:         geminiModel,
		GeminiFallbackModel: geminiFallbackModel,
		GroupIDs:            groupIDs,
		BotPhone:            botPhone,
		ReplyDelayMinMs:     replyDelayMinMs,
		ReplyDelayMaxMs:     replyDelayMaxMs,
		ShowTyping:          showTyping,
		DisabledNotifs:      disabledNotifs,
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}

func getenvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getenvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}
