package chat

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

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

func (r *Reader) afkLine(afk map[domain.MemberID]time.Time) string {
	if len(afk) == 0 {
		return ""
	}
	var names []string
	for _, member := range r.config.Members {
		if _, ok := afk[member.ID]; ok {
			names = append(names, "@"+literal(member.Name))
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "AFK: " + strings.Join(names, ", ")
}

func (r *Reader) statusText(standing port.Standing) string {
	record := fmt.Sprintf("Record: %d certified, %d rejected", len(standing.Certified), len(standing.Rejected))
	afk := r.afkLine(standing.AFK)
	award := r.awardStatusSummary(standing)
	if len(standing.Open) == 0 {
		last := ""
		if standing.Latest.Number != 0 {
			last = fmt.Sprintf("Last: %s (#%d), %s", literal(standing.Latest.Person), standing.Latest.Number, standing.Latest.Status)
		}
		return sections(lines("No vote right now", last, record, afk), award, lines(r.config.nominateUsage(), "More: !gtlist · !gthelp"))
	}
	summary := make([]string, 0, len(standing.Open))
	var finish []string
	waitingActiveCount := 0
	for _, open := range standing.Open {
		line, waitingAFK := r.openLine(open, standing.AFK)
		summary = append(summary, line)
		if !waitingAFK {
			waitingActiveCount++
		}
		if !open.LockedAt.IsZero() {
			nominator, _ := r.member(string(open.Nominator))
			finish = append(finish, fmt.Sprintf("Finish now: !final %d (@%s)", open.Number, literal(nominator.Name)))
		}
	}
	keys := []string{r.config.voteHelpKeys()}
	v := r.config.votePrefix()
	if len(standing.Open) > 1 && waitingActiveCount != 1 {
		keys = []string{fmt.Sprintf("Vote: %sY %d yes · %sN %d no · %sC %d clear", v, standing.Open[0].Number, v, standing.Open[0].Number, v, standing.Open[0].Number)}
	}
	if only := standing.Open[0]; len(standing.Open) == 1 && only.LockedAt.IsZero() && only.Photos == domain.NoPhotos {
		addCmd := "!!gt"
		if r.config.SingleBangAI {
			addCmd = "!gt"
		}
		keys = append(keys, "Add photos: "+addCmd+" "+literal(only.Person))
	}
	return sections(lines(append(summary, record, afk)...), award, lines(append(append(keys, finish...), "More: !gtlist · !gthelp")...))
}

func (r *Reader) openLine(open port.NominationView, afk map[domain.MemberID]time.Time) (string, bool) {
	members := len(r.config.Members)
	if !open.LockedAt.IsZero() {
		left := max(0, int(math.Round((domain.ResultDelay - r.config.Now().Sub(open.LockedAt)).Seconds())))
		return fmt.Sprintf("Nomination %d: %s, %d/%d votes in, locked. Result in about %ds.", open.Number, literal(open.Person), members, members, left), false
	}
	ballot := make([]string, 0, members)
	hasUnvotedActive, hasUnvotedAFK := false, false
	for _, member := range r.config.Members {
		switch open.Votes[member.ID] {
		case domain.Yes:
			ballot = append(ballot, "✅ "+literal(member.Name))
		case domain.No:
			ballot = append(ballot, "❌ "+literal(member.Name))
		default:
			if _, isAFK := afk[member.ID]; isAFK {
				ballot = append(ballot, "💤 "+literal(member.Name))
				hasUnvotedAFK = true
			} else {
				ballot = append(ballot, "⏳ "+literal(member.Name))
				hasUnvotedActive = true
			}
		}
	}
	waitingOnlyAFK := hasUnvotedAFK && !hasUnvotedActive
	line := fmt.Sprintf("Nomination %d: %s, %d/%d votes in: %s", open.Number, literal(open.Person), len(open.Votes), members, strings.Join(ballot, " · "))
	if waitingOnlyAFK {
		line += " (waiting on AFK)"
	}
	return line, waitingOnlyAFK
}
