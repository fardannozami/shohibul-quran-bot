package domain

import "context"

// ReadingReminder is a user who opted in (by DMing the bot first) to receive a
// personal daily reminder to read the Qur'an at a random time of day.
type ReadingReminder struct {
	UserID  string
	ChatJID string
	// LastSent is the local date ("2006-01-02") the reminder was last sent,
	// or "" if never. Persisted so a restart doesn't send twice in a day.
	LastSent string
}

type ReadingReminderRepository interface {
	SetReadingReminder(ctx context.Context, userID, chatJID string) error
	DeleteReadingReminder(ctx context.Context, userID string) error
	// GetReadingReminder returns nil if the user hasn't opted in.
	GetReadingReminder(ctx context.Context, userID string) (*ReadingReminder, error)
	ListReadingReminders(ctx context.Context) ([]*ReadingReminder, error)
	MarkReadingReminderSent(ctx context.Context, userID, date string) error
}
