package main

import (
	"context"
	"log/slog"

	aicommand "gentalent/internal/ai/app/command"
	aidomain "gentalent/internal/ai/domain"
	"gentalent/internal/nominations/delivery/chat"
)

type sameChecks = searches[chat.SameCheck, chat.SameResult]

func newSameChecks(judge *aicommand.SameJudge, workers int, log *slog.Logger) sameChecks {
	return newSameChecksWithSlots(judge, workers, nil, log)
}

func newSameChecksWithSlots(judge *aicommand.SameJudge, workers int, slots chan struct{}, log *slog.Logger) sameChecks {
	run := func(ctx context.Context, check chat.SameCheck) chat.SameResult {
		verdict, err := judge.Judge(ctx, aidomain.SameQuestion{
			First:  aidomain.SameCandidate{Name: check.First.Name, Spellings: check.First.Spellings, Pitches: check.First.Pitches},
			Second: aidomain.SameCandidate{Name: check.Second.Name, Spellings: check.Second.Spellings, Pitches: check.Second.Pitches},
			Dir:    check.Dir,
		})
		if err != nil {
			log.WarnContext(ctx, "same check failed", "same_check", check.Number, "error", err)
			return chat.SameResult{Number: check.Number, Failure: err.Error()}
		}
		return chat.SameResult{
			Number:   check.Number,
			Same:     verdict.Same,
			Reason:   verdict.Reason,
			Provider: verdict.Provider,
		}
	}
	interrupted := func(check chat.SameCheck, err error) chat.SameResult {
		return chat.SameResult{Number: check.Number, Failure: err.Error()}
	}
	return newSearchesWithSlots(workers, slots, run, interrupted)
}
