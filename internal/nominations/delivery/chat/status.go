package chat

import (
	"context"
	"fmt"
	"math"
	"strings"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

func (b *Bot) status(ctx context.Context, from Member, msg Message, match []string) error {
	text, err := b.StatusReport(ctx)
	if err != nil {
		return err
	}
	return b.say(ctx, msg, text)
}

func (r *Reader) statusText(standing port.Standing) string {
	record := fmt.Sprintf("Record: %d certified, %d rejected", len(standing.Certified), len(standing.Rejected))
	award := r.awardStatusSummary(standing)
	if len(standing.Open) == 0 {
		last := ""
		if standing.Latest.Number != 0 {
			last = fmt.Sprintf("Last: %s (#%d), %s", literal(standing.Latest.Person), standing.Latest.Number, standing.Latest.Status)
		}
		return sections(lines("No vote right now", last, record), award, lines(r.config.nominateUsage(), "More: !gtlist · !gthelp"))
	}
	summary := make([]string, 0, len(standing.Open))
	var finish []string
	for _, open := range standing.Open {
		summary = append(summary, r.openLine(open))
		if !open.LockedAt.IsZero() {
			nominator, _ := r.member(string(open.Nominator))
			finish = append(finish, fmt.Sprintf("Finish now: !final %d (@%s)", open.Number, literal(nominator.Name)))
		}
	}
	keys := []string{r.config.voteHelpKeys()}
	v := r.config.votePrefix()
	if len(standing.Open) > 1 {
		keys = []string{fmt.Sprintf("Vote: %sY %d yes · %sN %d no · %sC %d clear", v, standing.Open[0].Number, v, standing.Open[0].Number, v, standing.Open[0].Number)}
	}
	if only := standing.Open[0]; len(standing.Open) == 1 && only.LockedAt.IsZero() && only.Photos == domain.NoPhotos {
		addCmd := "!!gt"
		if r.config.SingleBangAI {
			addCmd = "!gt"
		}
		keys = append(keys, "Add photos: "+addCmd+" "+literal(only.Person))
	}
	return sections(lines(append(summary, record)...), award, lines(append(append(keys, finish...), "More: !gtlist · !gthelp")...))
}

func (r *Reader) openLine(open port.NominationView) string {
	members := len(r.config.Members)
	if !open.LockedAt.IsZero() {
		left := max(0, int(math.Round((domain.ResultDelay - r.config.Now().Sub(open.LockedAt)).Seconds())))
		return fmt.Sprintf("Nomination %d: %s, %d/%d votes in, locked. Result in about %ds.", open.Number, literal(open.Person), members, members, left)
	}
	ballot := make([]string, 0, members)
	for _, member := range r.config.Members {
		switch open.Votes[member.ID] {
		case domain.Yes:
			ballot = append(ballot, "✅ "+literal(member.Name))
		case domain.No:
			ballot = append(ballot, "❌ "+literal(member.Name))
		default:
			ballot = append(ballot, "⏳ "+literal(member.Name))
		}
	}
	return fmt.Sprintf("Nomination %d: %s, %d/%d votes in: %s", open.Number, literal(open.Person), len(open.Votes), members, strings.Join(ballot, " · "))
}
