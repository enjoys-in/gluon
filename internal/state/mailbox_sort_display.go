package state

import (
	"strings"
)

// extractSortDisplayName returns what DISPLAYFROM and DISPLAYTO sort by (RFC 5957 section 3): the decoded display name
// of the first address, else its addr-mailbox@addr-host. A group counts by its name, like the group's ENVELOPE address.
func extractSortDisplayName(value string) string {
	name, mailbox, host := firstHeaderAddress(value)

	if name = strings.TrimSpace(decodeHeaderText(name)); name != "" {
		return sortCaseMap(name)
	}

	if mailbox != "" && host != "" {
		return sortCaseMap(mailbox + "@" + host)
	}

	return sortCaseMap(mailbox)
}

type addressToken struct {
	text    string
	special byte
	comment bool
}

// firstHeaderAddress returns the display name, mailbox and host of the first address of an address list. For a group
// the mailbox is the group name.
func firstHeaderAddress(value string) (name, mailbox, host string) {
	var (
		words   []addressToken
		comment string
		haveAny bool
	)

	for tokens := lexAddressTokens(value); len(tokens) > 0; tokens = tokens[1:] {
		tok := tokens[0]

		switch {
		case tok.comment:
			if comment == "" {
				comment = strings.TrimSpace(tok.text)
			}

		case tok.special == ':':
			return "", joinAddressWords(words, " "), ""

		case tok.special == '<':
			mailbox, host = splitAddrSpec(angleAddrTokens(tokens[1:]))

			return joinAddressWords(words, " "), mailbox, host

		case tok.special == ',' || tok.special == ';' || tok.special == '>':
			if haveAny {
				mailbox, host = splitAddrSpec(words)

				return comment, mailbox, host
			}

		default:
			words, haveAny = append(words, tok), true
		}
	}

	mailbox, host = splitAddrSpec(words)

	return comment, mailbox, host
}

func angleAddrTokens(tokens []addressToken) []addressToken {
	var spec []addressToken

	for _, tok := range tokens {
		if tok.special == '>' {
			break
		}

		if !tok.comment {
			spec = append(spec, tok)
		}
	}

	// An obsolete route ("@a,@b:") comes before the addr-spec.
	for i, tok := range spec {
		if tok.special == ':' {
			return spec[i+1:]
		}
	}

	return spec
}

func splitAddrSpec(tokens []addressToken) (mailbox, host string) {
	for i, tok := range tokens {
		if tok.special == '@' {
			return joinAddressWords(tokens[:i], ""), joinAddressWords(tokens[i+1:], "")
		}
	}

	return joinAddressWords(tokens, ""), ""
}

func joinAddressWords(tokens []addressToken, sep string) string {
	words := make([]string, 0, len(tokens))

	for _, tok := range tokens {
		if tok.special == 0 {
			words = append(words, tok.text)
		}
	}

	return strings.Join(words, sep)
}

// lexAddressTokens splits an address list into atoms, quoted strings, comments and the specials <>@,;:.
func lexAddressTokens(value string) []addressToken {
	var tokens []addressToken

	for i := 0; i < len(value); {
		switch c := value[i]; {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++

		case c == '"' || c == '(':
			text, n := lexDelimited(value[i:])
			tokens = append(tokens, addressToken{text: text, comment: c == '('})
			i += n

		case strings.IndexByte("<>@,;:", c) >= 0:
			tokens = append(tokens, addressToken{special: c})
			i++

		default:
			end := i
			for end < len(value) && strings.IndexByte(" \t\r\n\"()<>@,;:", value[end]) < 0 {
				end++
			}

			tokens = append(tokens, addressToken{text: value[i:end]})
			i = end
		}
	}

	return tokens
}

// lexDelimited reads a quoted string or a (nested) comment at the start of s and returns its unescaped content and
// the number of bytes read.
func lexDelimited(s string) (string, int) {
	var (
		b     strings.Builder
		depth int
	)

	quoted := s[0] == '"'

	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])

		case quoted && c == '"':
			if i > 0 {
				return b.String(), i + 1
			}

		case !quoted && c == '(':
			if depth > 0 {
				b.WriteByte(c)
			}

			depth++

		case !quoted && c == ')':
			if depth--; depth == 0 {
				return b.String(), i + 1
			}

			b.WriteByte(c)

		default:
			b.WriteByte(c)
		}
	}

	return b.String(), len(s)
}
