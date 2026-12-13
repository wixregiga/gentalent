package port

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
)

type NominationView struct {
	Number    domain.NominationNumber
	Person    string
	Nominator domain.MemberID
	Status    domain.CertificationStatus
	Votes     map[domain.MemberID]domain.Vote
	LockedAt  time.Time
	Photos    domain.PhotoStatus
}

type WatchableWho struct {
	Number    domain.WhoSearchNumber
	StartedAt time.Time
}

type FaceOffView struct {
	Number     domain.FaceOffNumber
	Show       domain.AwardShowNumber
	Round      int
	FirstName  string
	SecondName string
	Votes      map[domain.MemberID]domain.FaceOffChoice
	OpenedAt   time.Time
	AllVotedAt time.Time
}

type AwardShowView struct {
	Number            domain.AwardShowNumber
	Kind              domain.AwardShowKind
	Period            string
	Pacing            domain.AwardShowPacing
	RemainingFaceOffs int
	NextScheduledAt   time.Time
	WaitingToOpen     bool
}

type ChampionView struct {
	Show       domain.AwardShowNumber
	Kind       domain.AwardShowKind
	Period     string
	PersonName string
	EndedAt    time.Time
}

type PeriodKey struct {
	Kind   domain.AwardShowKind
	Period string
}

type Standing struct {
	Open                   []NominationView
	Latest                 NominationView
	Certified              []string
	Rejected               []string
	Searching              []domain.NominationNumber
	WhoSearching           []domain.WhoSearchNumber
	SameJudging            []domain.SameCheckNumber
	PendingFixes           []domain.NameFixNumber
	PendingSameChecks      []domain.SameCheckNumber
	WatchableWho           []WatchableWho
	ActiveAwardShow        *AwardShowView
	OpenFaceOff            *FaceOffView
	ChampionMediaCreating  []domain.AwardShowNumber
	ChampionMediaRequested []domain.AwardShowNumber
	CasesCreating          []domain.CaseNumber
	CasesRequested         []domain.CaseNumber
	HasAwardShowHistory    bool
	ChampionCounts         map[string]int
	RecentChampions        []ChampionView
	CompletedPeriods       []PeriodKey
	SettledPeriods         []PeriodKey
	AFK                    map[domain.MemberID]time.Time
}

type StandingReader interface {
	Standing(ctx context.Context) (Standing, error)
}

type Name struct {
	Alias   string
	Person  domain.PersonID
	Display string
	Open    bool
}

type NameReader interface {
	Names(ctx context.Context) ([]Name, error)
}
