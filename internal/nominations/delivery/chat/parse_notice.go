package chat

import (
	"slices"

	"gentalent/internal/nominations/domain"
)

type ParseNoticeKind string

const (
	ParseNoticeMultiNumberParsed   ParseNoticeKind = "multi_number_parsed"
	ParseNoticeStoppedBeforeNumber ParseNoticeKind = "stopped_before_number"
	ParseNoticeMultiNumberRefused  ParseNoticeKind = "multi_number_refused"
)

type DelimiterClass string

const (
	DelimiterNone       DelimiterClass = ""
	DelimiterComma      DelimiterClass = "comma"
	DelimiterPeriod     DelimiterClass = "period"
	DelimiterSemicolon  DelimiterClass = "semicolon"
	DelimiterColon      DelimiterClass = "colon"
	DelimiterExclaim    DelimiterClass = "exclamation"
	DelimiterQuestion   DelimiterClass = "question"
	DelimiterNewline    DelimiterClass = "newline"
	DelimiterSpacedDash DelimiterClass = "spaced_dash"
)

type ParseNotice struct {
	Kind          ParseNoticeKind
	Command       string
	MessageID     string
	Numbers       []domain.NominationNumber
	Delimiter     DelimiterClass
	RefusedNumber domain.NominationNumber
	Rule          domain.Rule
}

func refNumbers(refs []domain.Ref) []domain.NominationNumber {
	numbers := make([]domain.NominationNumber, 0, len(refs))
	for _, ref := range refs {
		if ref.Number != 0 {
			numbers = append(numbers, ref.Number)
		}
	}
	return numbers
}

func clauseNotices(command, messageID string, ref reference) ([]ParseNotice, []domain.NominationNumber) {
	numbers := refNumbers(ref.refs)
	var notices []ParseNotice
	var multi []domain.NominationNumber
	if ref.tokens >= 2 && len(numbers) >= 2 {
		multi = numbers
		notices = append(notices, ParseNotice{
			Kind:      ParseNoticeMultiNumberParsed,
			Command:   command,
			MessageID: messageID,
			Numbers:   slices.Clone(numbers),
		})
	}
	if ref.stoppedDelimiter != DelimiterNone && len(numbers) > 0 {
		notices = append(notices, ParseNotice{
			Kind:      ParseNoticeStoppedBeforeNumber,
			Command:   command,
			MessageID: messageID,
			Numbers:   slices.Clone(numbers),
			Delimiter: ref.stoppedDelimiter,
		})
	}
	return notices, multi
}

func secondaryRefusalNotice(command, messageID string, multiClauses [][]domain.NominationNumber, refusal domain.Refusal) (ParseNotice, bool) {
	if len(multiClauses) == 0 {
		return ParseNotice{}, false
	}
	var candidates []domain.NominationNumber
	if refusal.Ref.Number != 0 {
		candidates = append(candidates, refusal.Ref.Number)
	}
	candidates = append(candidates, refusal.Numbers...)
	for _, clause := range multiClauses {
		if len(clause) < 2 {
			continue
		}
		secondary := clause[1:]
		for _, candidate := range candidates {
			if slices.Contains(secondary, candidate) {
				return ParseNotice{
					Kind:          ParseNoticeMultiNumberRefused,
					Command:       command,
					MessageID:     messageID,
					Numbers:       slices.Clone(clause),
					RefusedNumber: candidate,
					Rule:          refusal.Rule,
				}, true
			}
		}
	}
	return ParseNotice{}, false
}

