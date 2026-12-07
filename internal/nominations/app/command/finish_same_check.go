package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type FinishSameCheck struct {
	Number   domain.SameCheckNumber
	Done     bool
	Same     bool
	Reason   string
	Provider string
	At       time.Time
}

type FinishSameCheckOutcome struct {
	Check domain.SameCheckNumber
	Award domain.AwardMergeEffects
}

type FinishSameCheckHandler struct {
	Groups port.GroupStore
}

func (h FinishSameCheckHandler) Handle(ctx context.Context, cmd FinishSameCheck, present port.Present[FinishSameCheckOutcome]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		show, active := group.ActiveAwardShow()
		faceOffs := group.FaceOffsOf(show.Number)
		var err error
		if cmd.Done {
			_, err = group.ResolveSameCheck(cmd.Number, cmd.Same, cmd.Reason, cmd.Provider, cmd.At)
		} else {
			_, err = group.FailSameCheck(cmd.Number, cmd.At)
		}
		return present(group, FinishSameCheckOutcome{Check: cmd.Number, Award: group.AwardEffectsSince(show, active, faceOffs)}, err)
	})
}
