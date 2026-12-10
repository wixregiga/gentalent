package chat

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

const (
	referenceWords      = 6
	suggestionRatio     = 0.85
	suggestionMinLength = 5
	firstNameMinLength  = 3
	rangeLimit          = 50
)

const rangeUsage = "Name Nominations by number, e.g. !!Y 12 or !!Y 12-14."

var (
	numberReference   = regexp.MustCompile(`^#?(\d+)(?:-#?(\d+))?(?:$|[\s.,:;!?])`)
	singleNumberToken = regexp.MustCompile(`^#?(\d+)(?:-#?(\d+))?$`)
	possessive        = regexp.MustCompile(`(?i)['’]s$`)
	leadingNoise      = ".:;,-\u2013\u2014 "
)

type reference struct {
	refs             []domain.Ref
	rest             string
	refused          string
	tokens           int
	stoppedDelimiter DelimiterClass
}

type names []port.Name

func (known names) leading(text string) reference {
	text = strings.TrimSpace(text)
	if named, ok := known.named(text); ok {
		return named
	}
	return known.unnamed(text)
}

func (known names) finalizing(text string) reference {
	if list, ok := parseNumberList(text); ok {
		return list
	}
	return known.leading(text)
}

func (known names) voting(text string) reference {
	if list, ok := parseNumberList(text); ok {
		return list
	}
	text = strings.TrimSpace(text)
	if named, ok := known.named(text); ok {
		return named
	}
	if spelled := known.closeSpelled(strings.Fields(text)); len(spelled) > 0 {
		return reference{refs: []domain.Ref{{Close: spelled}}}
	}
	return known.unnamed(text)
}

func (known names) named(text string) (reference, bool) {
	if match := numberReference.FindStringSubmatch(text); match != nil {
		return numbered(match, strings.TrimLeft(text[len(match[0]):], leadingNoise)), true
	}
	words := strings.Fields(text)
	for count := min(len(words), referenceWords); count > 0; count-- {
		key := spellingOf(strings.Join(words[:count], " "))
		if key == "" {
			continue
		}
		for _, name := range known {
			if name.Alias == string(key) {
				rest := strings.TrimLeft(strings.Join(words[count:], " "), leadingNoise)
				return reference{refs: []domain.Ref{{Person: name.Person}}, rest: rest}, true
			}
		}
	}
	return reference{}, false
}

func (known names) unnamed(text string) reference {
	if suggestion := known.nearMiss(strings.Fields(text)); suggestion != "" {
		return reference{refused: didYouMean(suggestion)}
	}
	return reference{rest: text}
}

func parseNumberList(text string) (reference, bool) {
	s := strings.TrimLeft(text, " \t")
	if s == "" {
		return reference{}, false
	}
	var refs []domain.Ref
	tokens := 0
	pos := 0
	stopped := DelimiterNone
	for pos < len(s) {
		end := scanNumericCandidate(s, pos)
		tok := s[pos:end]
		match := singleNumberToken.FindStringSubmatch(tok)
		if match == nil {
			if tokens == 0 {
				return reference{}, false
			}
			break
		}
		parsed := numbered(match, "")
		if parsed.refused != "" {
			return reference{refused: parsed.refused}, true
		}
		if len(refs)+len(parsed.refs) > rangeLimit {
			return reference{refused: rangeUsage}, true
		}
		refs = append(refs, parsed.refs...)
		tokens++
		pos = end
		if pos >= len(s) {
			break
		}
		if delimiter := listPunctDelimiter(s[pos]); delimiter != DelimiterNone {
			if startsWithNumberToken(strings.TrimLeft(s[pos+1:], " \t")) {
				stopped = delimiter
			}
			break
		}
		if s[pos] == '\n' || s[pos] == '\r' {
			if startsWithNumberToken(strings.TrimLeft(s[pos:], " \t\r\n")) {
				stopped = DelimiterNewline
			}
			break
		}
		if !isHorizontalSpace(s[pos]) {
			break
		}
		for pos < len(s) && isHorizontalSpace(s[pos]) {
			pos++
		}
		if pos >= len(s) {
			break
		}
		if s[pos] == '\n' || s[pos] == '\r' {
			if startsWithNumberToken(strings.TrimLeft(s[pos:], " \t\r\n")) {
				stopped = DelimiterNewline
			}
			break
		}
		if delimiter := listPunctDelimiter(s[pos]); delimiter != DelimiterNone {
			if startsWithNumberToken(strings.TrimLeft(s[pos+1:], " \t")) {
				stopped = delimiter
			}
			break
		}
		if afterDash, ok := cutSpacedDash(s[pos:]); ok {
			if startsWithNumberToken(strings.TrimLeft(afterDash, " \t")) {
				stopped = DelimiterSpacedDash
			}
			break
		}
	}
	if tokens == 0 {
		return reference{}, false
	}
	return reference{
		refs:             refs,
		rest:             strings.TrimLeft(s[pos:], leadingNoise),
		tokens:           tokens,
		stoppedDelimiter: stopped,
	}, true
}

func scanNumericCandidate(s string, start int) int {
	i := start
	for i < len(s) {
		ch := s[i]
		if isHorizontalSpace(ch) || ch == '\n' || ch == '\r' {
			break
		}
		if listPunctDelimiter(ch) != DelimiterNone {
			if ch == '.' && i > start && isASCII(s[i-1]) && i+1 < len(s) && isASCII(s[i+1]) {
				i++
				continue
			}
			break
		}
		i++
	}
	return i
}

func startsWithNumberToken(s string) bool {
	if s == "" {
		return false
	}
	end := scanNumericCandidate(s, 0)
	return singleNumberToken.MatchString(s[:end])
}

func isASCII(b byte) bool {
	return b >= '0' && b <= '9'
}

func isHorizontalSpace(b byte) bool {
	return b == ' ' || b == '\t'
}

func listPunctDelimiter(b byte) DelimiterClass {
	switch b {
	case ',':
		return DelimiterComma
	case '.':
		return DelimiterPeriod
	case ';':
		return DelimiterSemicolon
	case ':':
		return DelimiterColon
	case '!':
		return DelimiterExclaim
	case '?':
		return DelimiterQuestion
	default:
		return DelimiterNone
	}
}

func cutSpacedDash(s string) (string, bool) {
	for _, dash := range []string{"-", "\u2013", "\u2014"} {
		if rest, ok := strings.CutPrefix(s, dash); ok {
			if rest == "" || isHorizontalSpace(rest[0]) || rest[0] == '\n' || rest[0] == '\r' {
				return rest, true
			}
		}
	}
	return "", false
}

func numbered(match []string, rest string) reference {
	low, err := strconv.Atoi(match[1])
	if err != nil {
		return reference{refused: noNomination(match[1])}
	}
	high := low
	if match[2] != "" {
		if high, err = strconv.Atoi(match[2]); err != nil {
			return reference{refused: noNomination(match[2])}
		}
	}
	if low < 1 || high < low || high-low >= rangeLimit {
		return reference{refused: rangeUsage}
	}
	refs := make([]domain.Ref, high-low+1)
	for offset := range refs {
		refs[offset] = domain.Ref{Number: domain.NominationNumber(low + offset)}
	}
	return reference{refs: refs, rest: rest}
}

func (known names) nearMiss(words []string) string {
	if len(words) > 0 {
		first := spellingOf(possessive.ReplaceAllString(words[0], ""))
		if utf8.RuneCountInString(string(first)) >= firstNameMinLength {
			for _, name := range known {
				if fields := strings.Fields(name.Display); len(fields) > 0 && spellingOf(fields[0]) == first {
					return name.Display
				}
			}
		}
	}
	best, bestRatio := "", suggestionRatio
	for count := 1; count <= min(len(words), referenceWords); count++ {
		key := string(spellingOf(strings.Join(words[:count], " ")))
		if utf8.RuneCountInString(key) < suggestionMinLength {
			continue
		}
		for _, name := range known {
			if ratio := similarity(key, name.Alias); ratio >= bestRatio {
				best, bestRatio = name.Display, ratio
			}
		}
	}
	return best
}

func didYouMean(suggestion string) string {
	return "Did you mean " + literal(suggestion) + "? Name them exactly as the bot shows them."
}

func noNomination(number string) string {
	return "There is no Nomination " + number + "."
}
