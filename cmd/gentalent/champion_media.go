package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	aidomain "gentalent/internal/ai/domain"
	aiport "gentalent/internal/ai/port"
	"gentalent/internal/nominations/delivery/chat"
)

type championMediaSearches = searches[chat.ChampionMediaJob, chat.ChampionMediaResult]

func (a aiAgents) championCreator(mode string) aiport.ChampionMediaCreator {
	if mode == crownedPhotoMode {
		return a.crownedPhoto
	}
	return a.championPortrait
}

func newChampionMediaSearchesWithSlots(creator aiport.ChampionMediaCreator, workers int, slots chan struct{}, log *slog.Logger) championMediaSearches {
	run := func(ctx context.Context, job chat.ChampionMediaJob) chat.ChampionMediaResult {
		made, err := creator.Create(ctx, aidomain.ChampionSubject{
			Name: job.ChampionName, Period: job.Period, Dir: job.Dir, FallbackPhoto: job.FallbackPhoto,
		})
		if err != nil {
			log.WarnContext(ctx, "champion media failed", "award_show", job.Show, "error", err)
			return chat.ChampionMediaResult{Show: job.Show, Failure: err.Error()}
		}
		return chat.ChampionMediaResult{Show: job.Show, Path: made.Path, Provider: made.Provider}
	}
	interrupted := func(job chat.ChampionMediaJob, err error) chat.ChampionMediaResult {
		return chat.ChampionMediaResult{Show: job.Show, Failure: err.Error()}
	}
	return newSearchesWithSlots(workers, slots, run, interrupted)
}

func (e *engine) claimChampionMedia(ctx context.Context) error {
	if e.champion.run == nil {
		return nil
	}
	jobs, err := e.bot.ClaimChampionMedia(ctx)
	if err != nil {
		return fmt.Errorf("claim champion media: %w", err)
	}
	for _, job := range jobs {
		e.champion.start(ctx, job)
	}
	return nil
}

func (e *engine) receiveChampionMedia(ctx context.Context, result chat.ChampionMediaResult) error {
	if err := e.bot.ReceiveChampionMedia(ctx, result); err != nil {
		e.champion.kept = append(e.champion.kept, result)
		return fmt.Errorf("champion media for award show %d, retried next poll: %w", result.Show, err)
	}
	e.champion.running--
	return nil
}

func (e *engine) receiveKeptChampionMedia(ctx context.Context) error {
	kept := e.champion.kept
	e.champion.kept = nil
	var err error
	for _, result := range kept {
		err = errors.Join(err, e.receiveChampionMedia(ctx, result))
	}
	return err
}
