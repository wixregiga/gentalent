package chat

import (
	"errors"
	"fmt"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type wording struct {
	bot   *Bot
	group *domain.Group
	typed map[domain.Spelling]string
}

func present[R any](b *Bot, key string, typed map[domain.Spelling]string, words func(wording, R) []port.Reply) port.Present[R] {
	return presentWithRefusal(b, key, typed, nil, words)
}

func presentWithRefusal[R any](b *Bot, key string, typed map[domain.Spelling]string, onRefusal func(domain.Refusal), words func(wording, R) []port.Reply) port.Present[R] {
	return func(group *domain.Group, result R, err error) ([]port.Reply, error) {
		w := wording{bot: b, group: group, typed: typed}
		var refusal domain.Refusal
		if errors.As(err, &refusal) {
			if onRefusal != nil {
				onRefusal(refusal)
			}
			text, worded := w.refusal(refusal)
			if !worded {
				return nil, err
			}
			return keyed(key, []port.Reply{{Text: text}}), nil
		}
		if err != nil {
			return nil, err
		}
		return keyed(key, words(w, result)), nil
	}
}

func keyed(key string, replies []port.Reply) []port.Reply {
	for i := range replies {
		replies[i].Key = fmt.Sprintf("%s/%d", key, i+1)
	}
	return replies
}

func eventKey(kind string, at time.Time) string {
	return kind + "/" + at.UTC().Format(time.RFC3339Nano)
}

func (w wording) nomination(number domain.NominationNumber) domain.Nomination {
	nomination, _ := w.group.Nomination(number)
	return nomination
}

func (w wording) name(number domain.NominationNumber) string {
	return w.person(w.nomination(number).Person) + fmt.Sprintf(" (#%d)", number)
}

func (w wording) person(id domain.PersonID) string {
	if person, ok := w.group.Person(id); ok {
		return literal(person.Name)
	}
	return ""
}

func (w wording) canonicalPerson(id domain.PersonID) string {
	if person, ok := w.group.CanonicalPerson(id); ok {
		return literal(person.Name)
	}
	return w.person(id)
}

func (w wording) named(ref domain.Ref) string {
	if known := w.person(ref.Person); known != "" {
		return known
	}
	return literal(w.typed[ref.Spelling])
}

func (w wording) member(id domain.MemberID) string {
	member, _ := w.bot.member(string(id))
	return "@" + literal(member.Name)
}

func (w wording) votesIn(nomination domain.Nomination) string {
	return fmt.Sprintf("%d/%d votes in.", len(nomination.Votes), len(w.bot.config.Members))
}

func (w wording) listed(numbers []domain.NominationNumber) []string {
	listed := make([]string, len(numbers))
	for i, number := range numbers {
		nomination := w.nomination(number)
		person, _ := w.group.Person(nomination.Person)
		listed[i] = listedNomination(number, person.Name, len(nomination.Votes), len(w.bot.config.Members))
	}
	return listed
}

func (w wording) latestOf(person domain.PersonID) (domain.Nomination, bool) {
	canonical := w.group.Canonical(person)
	nominations := w.group.Nominations()
	for i := len(nominations) - 1; i >= 0; i-- {
		if nominations[i].Person == canonical && nominations[i].MergedInto == "" {
			return nominations[i], true
		}
	}
	return domain.Nomination{}, false
}
