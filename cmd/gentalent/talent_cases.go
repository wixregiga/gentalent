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

type caseSearches = searches[chat.CaseJob, chat.CaseResult]

func newCaseSearchesWithSlots(creator aiport.CaseCreator, workers int, slots chan struct{}, log *slog.Logger) caseSearches {
	run := func(ctx context.Context, job chat.CaseJob) chat.CaseResult {
		made, err := creator.MakeCase(ctx, aidomain.CaseSubject{
			FirstName:           job.FirstName,
			SecondName:          job.SecondName,
			Context:             job.Context,
			Dir:                 job.Dir,
			FirstFallbackPhoto:  job.FirstFallbackPhoto,
			SecondFallbackPhoto: job.SecondFallbackPhoto,
		})
		if err != nil {
			log.WarnContext(ctx, "case creation failed", "case", job.Number, "error", err)
			return chat.CaseResult{Number: job.Number, Failure: err.Error()}
		}
		return chat.CaseResult{
			Number:      job.Number,
			FirstCase:   made.FirstCase,
			SecondCase:  made.SecondCase,
			Pick:        made.Pick,
			FirstPhoto:  made.FirstPhoto,
			SecondPhoto: made.SecondPhoto,
			Provider:    made.Provider,
		}
	}
	interrupted := func(job chat.CaseJob, err error) chat.CaseResult {
		return chat.CaseResult{Number: job.Number, Failure: err.Error()}
	}
	return newSearchesWithSlots(workers, slots, run, interrupted)
}

func (e *engine) claimCases(ctx context.Context) error {
	if e.cases.run == nil {
		return nil
	}
	jobs, err := e.bot.ClaimCases(ctx)
	if err != nil {
		return fmt.Errorf("claim cases: %w", err)
	}
	for _, job := range jobs {
		e.cases.start(ctx, job)
	}
	return nil
}

func (e *engine) receiveCase(ctx context.Context, result chat.CaseResult) error {
	if err := e.bot.ReceiveCase(ctx, result); err != nil {
		e.cases.kept = append(e.cases.kept, result)
		return fmt.Errorf("deliver case %d, retried next poll: %w", result.Number, err)
	}
	e.cases.running--
	return nil
}

func (e *engine) receiveKeptCases(ctx context.Context) error {
	kept := e.cases.kept
	e.cases.kept = nil
	var err error
	for _, result := range kept {
		err = errors.Join(err, e.receiveCase(ctx, result))
	}
	return err
}
