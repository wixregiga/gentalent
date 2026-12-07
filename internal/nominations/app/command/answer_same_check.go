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

type AnswerSameCheckOutcome struct {
	Check     domain.SameCheckNumber
	IgnoredNo bool
	Award     domain.AwardMergeEffects
}

type AnswerSameCheckHandler struct {
	Groups port.GroupStore
}

func (h AnswerSameCheckHandler) Handle(ctx context.Context, cmd AnswerSameCheck, present port.Present[AnswerSameCheckOutcome]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		show, active := group.ActiveAwardShow()
		faceOffs := group.FaceOffsOf(show.Number)
		outcome := AnswerSameCheckOutcome{Check: cmd.Check}
		var err error
		if cmd.Agrees {
			_, err = group.AgreeToSameCheck(cmd.By, cmd.Check, cmd.At)
		} else {
			_, outcome.IgnoredNo, err = group.RejectSameCheck(cmd.By, cmd.Check, cmd.At)
		}
		outcome.Award = group.AwardEffectsSince(show, active, faceOffs)
		return present(group, outcome, err)
	})
}
