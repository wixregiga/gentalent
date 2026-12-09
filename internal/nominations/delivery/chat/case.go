package chat

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

const caseTextLimit = 800

type CaseJob struct {
	Number              int
	FirstName           string
	SecondName          string
	Context             string
	Dir                 string
	FirstFallbackPhoto  string
	SecondFallbackPhoto string
}

type CaseResult struct {
	Number      int
	FirstCase   string
	SecondCase  string
	Pick        string
	FirstPhoto  string
	SecondPhoto string
	Provider    string
	Failure     string
}

func (b *Bot) requestCase(ctx context.Context, from Member, msg Message, bang string, extra []string) error {
	if !b.config.SingleBangAI && bang == "!" {
		return nil
	}
	if len(extra) > 0 {
		return b.say(ctx, msg, "Use "+b.config.awardCaseCommand()+".")
	}
	now := b.config.Now()
	if err := b.advanceDueFaceOffsFor(ctx, msg, now); err != nil {
		return err
	}
	label := ""
	standing, err := b.standing.Handle(ctx)
	if err != nil {
		return err
	}
	if standing.ActiveAwardShow != nil {
		label = awardShowTitle(standing.ActiveAwardShow.Kind, standing.ActiveAwardShow.Period)
	}
	cmd := command.RequestFaceOffCase{
		MessageID: msg.ID,
		By:        from.ID,
		Context:   label,
		At:        now,
	}
	return b.requestFaceOffCase.Handle(ctx, cmd, present(b, msg.ID, nil, func(w wording, created domain.Case) []port.Reply {
		return []port.Reply{{
			Text: fmt.Sprintf("Making the case for #1 %s vs #2 %s. The answer follows here.",
				w.canonicalPerson(created.First), w.canonicalPerson(created.Second)),
		}}
	}))
}

func (b *Bot) ClaimCases(ctx context.Context) ([]CaseJob, error) {
	claimed, err := b.claimCases.Handle(ctx)
	if err != nil {
		return nil, err
	}
	jobs := make([]CaseJob, len(claimed))
	for i, item := range claimed {
		jobs[i] = CaseJob{
			Number:              int(item.Number),
			FirstName:           item.FirstName,
			SecondName:          item.SecondName,
			Context:             item.Context,
			Dir:                 b.caseDir(item.Number),
			FirstFallbackPhoto:  item.FirstFallbackPhoto,
			SecondFallbackPhoto: item.SecondFallbackPhoto,
		}
	}
	return jobs, nil
}

func (b *Bot) ReceiveCase(ctx context.Context, result CaseResult) error {
	number := domain.CaseNumber(result.Number)
	cmd := command.FinishCase{
		Number:   number,
		Provider: result.Provider,
	}
	if result.Failure == "" {
		if formatted := formatCaseBody(result.FirstCase, result.SecondCase, result.Pick); formatted != "" {
			cmd.Done = true
			cmd.Text = formatted
			cmd.FirstPhoto = strings.TrimSpace(result.FirstPhoto)
			cmd.SecondPhoto = strings.TrimSpace(result.SecondPhoto)
		}
	}
	return b.finishCase.Handle(ctx, cmd, present(b, fmt.Sprintf("case/%d", number), nil, func(w wording, item domain.Case) []port.Reply {
		return w.caseAnswer(item)
	}))
}

func (b *Bot) AbandonInterruptedCases(ctx context.Context) error {
	now := b.config.Now()
	return b.abandonCases.Handle(ctx, present(b, eventKey("case-abandoned", now), nil, func(w wording, abandoned []domain.Case) []port.Reply {
		replies := make([]port.Reply, len(abandoned))
		for i, item := range abandoned {
			replies[i] = port.Reply{
				Text: fmt.Sprintf("Making the case for #1 %s vs #2 %s was interrupted. Try again.",
					w.canonicalPerson(item.First), w.canonicalPerson(item.Second)),
			}
		}
		return replies
	}))
}

func (r *Reader) CasesRunning(ctx context.Context) ([]int, error) {
	standing, err := r.standing.Handle(ctx)
	if err != nil {
		return nil, err
	}
	running := make([]int, len(standing.CasesCreating))
	for i, number := range standing.CasesCreating {
		running[i] = int(number)
	}
	return running, nil
}

func (b *Bot) caseDir(number domain.CaseNumber) string {
	if b.config.MediaDir == "" {
		return ""
	}
	return filepath.Join(b.config.MediaDir, "cases", strconv.Itoa(int(number)))
}

func formatCaseBody(firstCase, secondCase, pick string) string {
	first := strings.Join(strings.Fields(firstCase), " ")
	second := strings.Join(strings.Fields(secondCase), " ")
	verdict := strings.Join(strings.Fields(pick), " ")
	if first == "" || second == "" || verdict == "" {
		return ""
	}
	return strings.Join([]string{first, second, verdict}, "\n")
}

func (w wording) caseAnswer(item domain.Case) []port.Reply {
	first := w.canonicalPerson(item.First)
	second := w.canonicalPerson(item.Second)
	if item.Status != domain.CaseReady {
		return []port.Reply{{
			Text: fmt.Sprintf("I couldn't make the case for #1 %s vs #2 %s right now. Try again.", first, second),
		}}
	}
	body := formatCaseMessage(first, second, item.Text)
	replies := []port.Reply{{
		Text: body,
		Tag:  fmt.Sprintf("case/%d", item.Number),
	}}
	if item.FirstPhoto != "" {
		replies = append(replies, port.Reply{
			Attachment: item.FirstPhoto,
			Tag:        fmt.Sprintf("case-photo-1/%d", item.Number),
		})
	}
	if item.SecondPhoto != "" {
		replies = append(replies, port.Reply{
			Attachment: item.SecondPhoto,
			Tag:        fmt.Sprintf("case-photo-2/%d", item.Number),
		})
	}
	return replies
}

func formatCaseMessage(firstName, secondName, stored string) string {
	parts := strings.Split(stored, "\n")
	if len(parts) != 3 {
		return inline(literal(stored), caseTextLimit)
	}
	firstLine := fmt.Sprintf("#1 %s: %s", firstName, literal(parts[0]))
	secondLine := fmt.Sprintf("#2 %s: %s", secondName, literal(parts[1]))
	pickLine := fmt.Sprintf("Pick: %s", literal(parts[2]))
	full := lines(firstLine, secondLine, pickLine)
	if utf8.RuneCountInString(full) <= caseTextLimit {
		return full
	}
	overhead := utf8.RuneCountInString(lines(
		fmt.Sprintf("#1 %s: ", firstName),
		fmt.Sprintf("#2 %s: ", secondName),
		"Pick: ",
	))
	available := max(60, caseTextLimit-overhead)
	pickCap := min(available/3, 200)
	eachCap := max(20, (available-pickCap)/2)
	return lines(
		fmt.Sprintf("#1 %s: %s", firstName, inline(literal(parts[0]), eachCap)),
		fmt.Sprintf("#2 %s: %s", secondName, inline(literal(parts[1]), eachCap)),
		fmt.Sprintf("Pick: %s", inline(literal(parts[2]), pickCap)),
	)
}
