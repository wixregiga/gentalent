package domain

import "time"

type MemberID string

type Member struct {
	ID    MemberID
	AFK   bool
	AFKAt time.Time
}
