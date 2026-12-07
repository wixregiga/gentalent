package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type ProposeSameCheck struct {
	MessageID string
	By        domain.MemberID
	First     domain.Ref
	Second    domain.Ref
	At        time.Time
}

type ProposeSameCheckOutcome struct {
	Check domain.SameCheckNumber
	Award domain.AwardMergeEffects
}

type ProposeSameCheckHandler struct {
	Groups port.GroupStore
}

func (h ProposeSameCheckHandler) Handle(ctx context.Context, cmd ProposeSameCheck, present port.Present[ProposeSameCheckOutcome]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		show, active := group.ActiveAwardShow()
		faceOffs := group.FaceOffsOf(show.Number)
		check, err := group.ProposeSameCheck(cmd.By, cmd.First, cmd.Second, cmd.At)
		return present(group, ProposeSameCheckOutcome{Check: check.Number, Award: group.AwardEffectsSince(show, active, faceOffs)}, err)
	})
}
