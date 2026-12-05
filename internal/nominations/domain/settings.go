package domain

import (
	"fmt"
	"time"
)

type SamePersonMode string

const (
	SameModeOff  SamePersonMode = "off"
	SameModeAI   SamePersonMode = "ai"
	SameModeVote SamePersonMode = "vote"
)

type Settings struct {
	GroupOpenNominationLimit      int
	MemberOpenNominationLimit     int
	SingleMessageNominationLimit  int
	AllowRenomination             bool
	AllowNameFixes                bool
	NameFixAgreementPercentage    int
	NameFixWindow                 time.Duration
	WhoSearchDailyLimit           int
	WhoNominateDelay              time.Duration
	WhoNominateWindow             time.Duration
	SamePersonMode                SamePersonMode
	SamePersonAgreementPercentage int
	SamePersonWindow              time.Duration
}

type Limit string

const (
	GroupOpenNominationLimit     Limit = "group open nomination limit"
	MemberOpenNominationLimit    Limit = "member open nomination limit"
	SingleMessageNominationLimit Limit = "single message nomination limit"
)

type LimitBelowOne struct {
	Limit Limit
	Value int
}

func (e LimitBelowOne) Error() string {
	return fmt.Sprintf("the %s is %d; it must be at least 1", e.Limit, e.Value)
}

type AgreementPercentageOutOfRange struct {
	Value int
}

func (e AgreementPercentageOutOfRange) Error() string {
	return fmt.Sprintf("the name fix agreement percentage is %d; it must be more than 0 and at most 100", e.Value)
}

type NameFixWindowBelowAnHour struct {
	Value time.Duration
}

func (e NameFixWindowBelowAnHour) Error() string {
	return fmt.Sprintf("the name fix window is %s; it must be at least one hour", e.Value)
}

type SameAgreementPercentageOutOfRange struct {
	Value int
}

func (e SameAgreementPercentageOutOfRange) Error() string {
	return fmt.Sprintf("the same person agreement percentage is %d; it must be more than 0 and at most 100", e.Value)
}

type SamePersonWindowBelowAnHour struct {
	Value time.Duration
}

func (e SamePersonWindowBelowAnHour) Error() string {
	return fmt.Sprintf("the same person window is %s; it must be at least one hour", e.Value)
}

type WhoNominateDelayBelowZero struct {
	Value time.Duration
}

func (e WhoNominateDelayBelowZero) Error() string {
	return fmt.Sprintf("the who nomination delay is %s; it must not be negative", e.Value)
}

type WhoNominateWindowBelowZero struct {
	Value time.Duration
}

func (e WhoNominateWindowBelowZero) Error() string {
	return fmt.Sprintf("the who nomination window is %s; it must not be negative", e.Value)
}

type InvalidSamePersonMode struct {
	Value SamePersonMode
}

func (e InvalidSamePersonMode) Error() string {
	return fmt.Sprintf("unknown same person mode %q", e.Value)
}
