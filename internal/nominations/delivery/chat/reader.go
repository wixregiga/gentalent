package chat

import (
	"context"
	"time"

	"gentalent/internal/nominations/app/query"
	"gentalent/internal/nominations/port"
)

type ReadPorts struct {
	Standing    port.StandingReader
	Names       port.NameReader
	Unrelayed   port.OutboxReader
	Entries     port.FeedbackReader
	Nominations port.NominationReader
}

type Reader struct {
	config      Config
	standing    query.StandingHandler
	names       query.NamesHandler
	unrelayed   query.UnrelayedHandler
	entries     query.FeedbackHandler
	nominations query.NominationsHandler
}

type NominationRecord struct {
	Number int
	Person string
	Status string
	Votes  int
}

func NewReader(config Config, ports ReadPorts) *Reader {
	return &Reader{
		config:      config,
		standing:    query.StandingHandler{Reader: ports.Standing},
		names:       query.NamesHandler{Reader: ports.Names},
		unrelayed:   query.UnrelayedHandler{Reader: ports.Unrelayed},
		entries:     query.FeedbackHandler{Reader: ports.Entries},
		nominations: query.NominationsHandler{Reader: ports.Nominations},
	}
}

type WatchableWho struct {
	Number    int
	StartedAt time.Time
}

func (r *Reader) Unrelayed(ctx context.Context) ([]Reply, error) {
	stored, err := r.unrelayed.Handle(ctx)
	if err != nil {
		return nil, err
	}
	replies := make([]Reply, len(stored))
	for i, reply := range stored {
		replies[i] = Reply{Key: reply.Key, Text: reply.Text, Attachment: reply.Attachment, Tag: reply.Tag, Announces: int(reply.Announces)}
	}
	return replies, nil
}

func (r *Reader) Feedback(ctx context.Context) ([]port.Feedback, error) {
	return r.entries.Handle(ctx)
}

func (r *Reader) StatusReport(ctx context.Context) (string, error) {
	standing, err := r.standing.Handle(ctx)
	if err != nil {
		return "", err
	}
	return r.statusText(standing), nil
}

func (r *Reader) SearchesRunning(ctx context.Context) ([]int, error) {
	standing, err := r.standing.Handle(ctx)
	if err != nil {
		return nil, err
	}
	running := make([]int, len(standing.Searching))
	for i, number := range standing.Searching {
		running[i] = int(number)
	}
	return running, nil
}

func (r *Reader) SameChecksRunning(ctx context.Context) ([]int, error) {
	standing, err := r.standing.Handle(ctx)
	if err != nil {
		return nil, err
	}
	running := make([]int, len(standing.SameJudging))
	for i, number := range standing.SameJudging {
		running[i] = int(number)
	}
	return running, nil
}

func (r *Reader) PendingNameFixes(ctx context.Context) ([]int, error) {
	standing, err := r.standing.Handle(ctx)
	if err != nil {
		return nil, err
	}
	pending := make([]int, len(standing.PendingFixes))
	for i, number := range standing.PendingFixes {
		pending[i] = int(number)
	}
	return pending, nil
}

func (r *Reader) PendingSameChecks(ctx context.Context) ([]int, error) {
	standing, err := r.standing.Handle(ctx)
	if err != nil {
		return nil, err
	}
	pending := make([]int, len(standing.PendingSameChecks))
	for i, number := range standing.PendingSameChecks {
		pending[i] = int(number)
	}
	return pending, nil
}

func (r *Reader) WatchableWhoSearches(ctx context.Context) ([]WatchableWho, error) {
	window := r.config.Settings.WhoNominateWindow
	if window == 0 {
		return nil, nil
	}
	standing, err := r.standing.Handle(ctx)
	if err != nil {
		return nil, err
	}
	now := r.config.Now()
	watchable := make([]WatchableWho, 0, len(standing.WatchableWho))
	for _, item := range standing.WatchableWho {
		if now.Sub(item.StartedAt) <= window {
			watchable = append(watchable, WatchableWho{Number: int(item.Number), StartedAt: item.StartedAt})
		}
	}
	return watchable, nil
}

func (r *Reader) member(id string) (Member, bool) {
	for _, member := range r.config.Members {
		if string(member.ID) == id {
			return member, true
		}
	}
	return Member{}, false
}

func (r *Reader) Nominations(ctx context.Context) ([]NominationRecord, error) {
	views, err := r.nominations.Handle(ctx)
	if err != nil {
		return nil, err
	}
	records := make([]NominationRecord, len(views))
	for i, view := range views {
		records[i] = NominationRecord{Number: int(view.Number), Person: view.Person, Status: string(view.Status), Votes: len(view.Votes)}
	}
	return records, nil
}
