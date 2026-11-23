package domain

import "time"

type Status string

const (
	StatusScheduled  Status = "scheduled"
	StatusReady      Status = "ready"
	StatusProcessing Status = "processing"
	StatusRetryWait  Status = "retry_wait"
	StatusPublished  Status = "published"
	StatusFailed     Status = "failed"
	StatusBlocked    Status = "blocked"
)

type Job struct {
	ID            string
	ContentID     string
	ChannelID     string
	Status        Status
	ScheduledAt   time.Time
	AvailableAt   time.Time
	Attempts      int
	MaxAttempts   int
	LockedAt      *time.Time
	LockOwner     string
	LastError     string
	TelegramMsgID int64
}

func (j Job) Publishable() bool {
	return j.Status == StatusReady || j.Status == StatusRetryWait
}
