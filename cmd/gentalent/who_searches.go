package main

import (
	"context"
	"log/slog"

	aicommand "gentalent/internal/ai/app/command"
	aidomain "gentalent/internal/ai/domain"
	"gentalent/internal/nominations/delivery/chat"
)

type whoSearches = searches[chat.WhoSearch, chat.WhoResult]

func newWhoSearches(identifier *aicommand.Identifier, workers int, log *slog.Logger) whoSearches {
	return newWhoSearchesWithSlots(identifier, workers, nil, log)
}

func newWhoSearchesWithSlots(identifier *aicommand.Identifier, workers int, slots chan struct{}, log *slog.Logger) whoSearches {
	run := func(ctx context.Context, search chat.WhoSearch) chat.WhoResult {
		if identifier == nil {
			log.WarnContext(ctx, "who search skipped; AI who search is disabled", "who_search", search.Number)
			return chat.WhoResult{Number: search.Number, Failure: "AI who search is disabled"}
		}
		found, err := identifier.Identify(ctx, aidomain.Description{Text: search.Description, Dir: search.Dir})
		if err != nil {
			log.WarnContext(ctx, "who search failed", "who_search", search.Number, "error", err)
			return chat.WhoResult{Number: search.Number, Failure: err.Error()}
		}
		return chat.WhoResult{
			Number: search.Number, NoMatch: !found.Found, Name: found.Name, Blurb: found.Blurb, Source: found.Source, Photo: found.Photo,
			Provider: found.Provider,
		}
	}
	interrupted := func(search chat.WhoSearch, err error) chat.WhoResult {
		return chat.WhoResult{Number: search.Number, Failure: err.Error()}
	}
	return newSearchesWithSlots(workers, slots, run, interrupted)
}
