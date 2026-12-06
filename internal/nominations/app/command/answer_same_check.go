package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type AnswerSameCheck struct {
	MessageID string
	By        domain.MemberID
	Check     domain.SameCheckNumber
	Agrees    bool
	At        time.Time
}

type AnswerSameResult struct {
	Check     domain.SameCheckNumber
	IgnoredNo bool
}

type AnswerSameCheckHandler struct {
	Groups port.GroupStore
}

func (h AnswerSameCheckHandler) Handle(ctx context.Context, cmd AnswerSameCheck, present port.Present[AnswerSameResult]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		if cmd.Agrees {
			check, err := group.AgreeToSameCheck(cmd.By, cmd.Check, cmd.At)
			return present(group, AnswerSameResult{Check: check.Number}, err)
		}
		check, ignoredNo, err := group.RejectSameCheck(cmd.By, cmd.Check, cmd.At)
		return present(group, AnswerSameResult{Check: check.Number, IgnoredNo: ignoredNo}, err)
	})
}
