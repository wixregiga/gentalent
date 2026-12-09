package command

import (
	"context"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type FinishCase struct {
	Number      domain.CaseNumber
	Done        bool
	Text        string
	FirstPhoto  string
	SecondPhoto string
	Provider    string
}

type FinishCaseHandler struct {
	Groups port.GroupStore
}

func (h FinishCaseHandler) Handle(ctx context.Context, cmd FinishCase, present port.Present[domain.Case]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		if !cmd.Done {
			failed, err := group.FailCase(cmd.Number)
			return present(group, failed, err)
		}
		ready, err := group.FinishCase(cmd.Number, cmd.Text, cmd.FirstPhoto, cmd.SecondPhoto, cmd.Provider)
		return present(group, ready, err)
	})
}
