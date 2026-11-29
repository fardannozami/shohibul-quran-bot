package domain

import "context"

type BotRepository interface {
	UserRepository
	ReportLogRepository
	DailyProgressRepository
	BadgeRepository
	DMSubscriptionRepository
	ReadingReminderRepository
	InitDatabase(ctx context.Context) error
}
