package command

import (
	"context"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type FinishChampionMedia struct {
	Show     domain.AwardShowNumber
	Done     bool
	Path     string
	Provider string
}

type FinishChampionMediaHandler struct {
	Groups port.GroupStore
}

func (h FinishChampionMediaHandler) Handle(ctx context.Context, cmd FinishChampionMedia, present port.Present[domain.AwardShow]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		if !cmd.Done {
			failed, err := group.FailChampionMedia(cmd.Show)
			return present(group, failed, err)
		}
		ready, err := group.AttachChampionMedia(cmd.Show, cmd.Path, cmd.Provider)
		return present(group, ready, err)
	})
}
