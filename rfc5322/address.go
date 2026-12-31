package rfc5322

import (
	"mime"
	"net/mail"
	"strings"

	"github.com/ProtonMail/gluon/rfcparser"
)

// 3.4.  Address Specification

type parsedMailbox struct {
	name    string
	route   string
	address string
	comment string
}

type addressListItem struct {
	name      string
	isGroup   bool
	mailboxes []*parsedMailbox
}

func toMailAddresses(items []*addressListItem) []*mail.Address {
	var result []*mail.Address

	for _, item := range items {
		for _, m := range item.mailboxes {
			result = append(result, &mail.Address{Name: m.name, Address: m.address})
		}
	}

	return result
}

func toAddressGroups(items []*addressListItem) []*AddressGroup {
	result := make([]*AddressGroup, 0, len(items))

	for _, item := range items {
		group := &AddressGroup{Name: item.name, IsGroup: item.isGroup}

		for _, m := range item.mailboxes {
			name := m.name
			if name == "" {
				name = m.comment
			}

			group.Addresses = append(group.Addresses, &Address{Name: name, Route: m.route, Address: m.address})
		}

		result = append(result, group)
	}

	return result
}

func parseAddressList(p *Parser) ([]*addressListItem, error) {
	// address-list    =   (address *("," address)) / obs-addr-list
	//  *([CFWS] ",") address *("," [address / CFWS])
	// We extended this rule to allow ';' as separator
	var result []*addressListItem

	isSep := func(tokenType rfcparser.TokenType) bool {
		return tokenType == rfcparser.TokenTypeComma || tokenType == rfcparser.TokenTypeSemicolon
	}

	// *([CFWS] ",")
	for {
		if _, err := tryParseCFWS(p.parser); err != nil {
			return nil, err
		}

		if ok, err := p.parser.MatchesWith(isSep); err != nil {
			return nil, err
		} else if !ok {
			break
		}
	}

	var groupConsumedSemiColon bool
	// Address
	{
		addr, gConsumedSemiColon, err := parseAddress(p)
		if err != nil {
			return nil, err
		}

		groupConsumedSemiColon = gConsumedSemiColon

		result = append(result, addr)
	}

	// *("," [address / CFWS])
	for {
		if ok, err := p.parser.MatchesWith(isSep); err != nil {
			return nil, err
		} else if !ok { // see `parseAddress` comment about why this is necessary.
			if !groupConsumedSemiColon || p.parser.CurrentToken().TType == rfcparser.TokenTypeEOF {
				break
			}
		}

		if ok, err := tryParseCFWS(p.parser); err != nil {
			return nil, err
		} else if ok {
			// Only continue if the next input is EOF or comma or we can run into issues with parsing
			// the `',' address` rules.
			if p.parser.Check(rfcparser.TokenTypeEOF) || p.parser.CheckWith(isSep) {
				continue
			}
		}

		// Check there is still input to be processed before continuing.
		if p.parser.Check(rfcparser.TokenTypeEOF) {
			break
		}

		// address
		addr, consumedSemiColon, err := parseAddress(p)
		if err != nil {
			return nil, err
		}

		groupConsumedSemiColon = consumedSemiColon

		result = append(result, addr)
	}

	return result, nil
}

// The boolean parameter represents whether a group consumed a ';' separator. This is necessary to disambiguate
// an address list where we have the sequence ` g:<address>;<address>` since we also allow groups to have optional
// `;` terminators.
func parseAddress(p *Parser) (*addressListItem, bool, error) {
	//    address         =   mailbox / group
	//    name-addr       =   [display-name] angle-addr
	//    group           =   display-name ":" [group-list] ";" [CFWS]
	//
	if _, err := tryParseCFWS(p.parser); err != nil {
		return nil, false, err
	}

	// check addr-spec standalone
	if p.parser.Check(rfcparser.TokenTypeLess) {
		route, addr, err := parseAngleAddrWithRoute(p.parser)
		if err != nil {
			return nil, false, err
		}

		return &addressListItem{mailboxes: []*parsedMailbox{{route: route, address: addr}}}, false, nil
	}

	parserState := p.SaveState()

	if address, err := parseMailbox(p); err == nil {
		return &addressListItem{mailboxes: []*parsedMailbox{address}}, false, nil
	}

	p.RestoreState(parserState)

	group, didConsumeSemicolon, err := parseGroup(p)
	if err != nil {
		return nil, false, err
	}

	return group, didConsumeSemicolon, nil
}

func parseGroup(p *Parser) (*addressListItem, bool, error) {
	// nolint:dupword
	// group           =   display-name ":" [group-list] ";" [CFWS]
	// group-list      =   mailbox-list / CFWS / obs-group-list
	// obs-group-list  =   1*([CFWS] ",") [CFWS]
	//
	// nolint:dupword
	// mailbox-list    =   (mailbox *("," mailbox)) / obs-mbox-list
	// obs-mbox-list   =   *([CFWS] ",") mailbox *("," [mailbox / CFWS])
	//
	// This version allows an optional ';' and a group wrapped in quotes.
	// Parse the display name first so its quotes are not mistaken for a group wrapper.
	parserState := p.SaveState()
	var hasQuotes bool
	name, err := parseDisplayName(p.parser)
	if err != nil || !p.parser.Check(rfcparser.TokenTypeColon) {
		p.RestoreState(parserState)

		hasQuotes, err = p.parser.Matches(rfcparser.TokenTypeDQuote)
		if err != nil {
			return nil, false, err
		}

		if name, err = parseDisplayName(p.parser); err != nil {
			return nil, false, err
		}
	}

	if err := p.parser.Consume(rfcparser.TokenTypeColon, "expected ':' for group start"); err != nil {
		return nil, false, err
	}

	var didConsumeSemicolon bool

	result := &addressListItem{name: name, isGroup: true}

	if ok, err := p.parser.Matches(rfcparser.TokenTypeSemicolon); err != nil {
		return nil, false, err
	} else if !ok {

		// *([CFWS] ",")
		for {
			if _, err := tryParseCFWS(p.parser); err != nil {
				return nil, false, err
			}

			if ok, err := p.parser.Matches(rfcparser.TokenTypeComma); err != nil {
				return nil, false, err
			} else if !ok {
				break
			}
		}

		// A quote can end a wrapped group or start a mailbox's quoted display name.
		if !p.parser.Check(rfcparser.TokenTypeEOF) && !p.parser.Check(rfcparser.TokenTypeSemicolon) &&
			(!hasQuotes || !p.parser.Check(rfcparser.TokenTypeDQuote)) {
			// Mailbox
			var parsedFirstMailbox bool

			{
				parserState := p.SaveState()
				mailbox, err := parseMailbox(p)
				if err != nil {
					p.RestoreState(parserState)
				} else {
					parsedFirstMailbox = true
					result.mailboxes = append(result.mailboxes, mailbox)
				}
			}

			// *("," [mailbox / CFWS])
			if parsedFirstMailbox {
				for {
					if ok, err := p.parser.Matches(rfcparser.TokenTypeComma); err != nil {
						return nil, false, err
					} else if !ok {
						break
					}

					if _, err := tryParseCFWS(p.parser); err != nil {
						return nil, false, err
					}

					// The CFWS can stand alone, or lead into the next mailbox.
					if p.parser.Check(rfcparser.TokenTypeComma) || p.parser.Check(rfcparser.TokenTypeSemicolon) ||
						p.parser.Check(rfcparser.TokenTypeEOF) || (hasQuotes && p.parser.Check(rfcparser.TokenTypeDQuote)) {
						continue
					}

					// Mailbox
					mailbox, err := parseMailbox(p)
					if err != nil {
						return nil, false, err
					}

					result.mailboxes = append(result.mailboxes, mailbox)
				}
			} else {
				// If we did not parse a mailbox then we must parse CWFS
				if err := parseCFWS(p.parser); err != nil {
					return nil, false, err
				}
			}
		}

		consumedSemicolon, err := p.parser.Matches(rfcparser.TokenTypeSemicolon)
		if err != nil {
			return nil, false, err
		}

		didConsumeSemicolon = consumedSemicolon
	} else {
		didConsumeSemicolon = true
	}

	if _, err := tryParseCFWS(p.parser); err != nil {
		return nil, false, err
	}

	if hasQuotes {
		if err := p.parser.Consume(rfcparser.TokenTypeDQuote, `expected '"' for group end`); err != nil {
			return nil, false, err
		}
	}

	return result, didConsumeSemicolon, nil
}

func parseMailbox(p *Parser) (*parsedMailbox, error) {
	//    mailbox         =   name-addr / addr-spec
	parserState := p.SaveState()

	if addr, err := parseNameAddr(p.parser); err == nil {
		return addr, nil
	}

	p.RestoreState(parserState)

	start := p.offset()

	addr, err := parseAddrSpec(p.parser)
	if err != nil {
		return nil, err
	}

	return &parsedMailbox{
		address: addr,
		comment: lastComment(p.source.data[start:p.offset()]),
	}, nil
}

func parseNameAddr(p *rfcparser.Parser) (*parsedMailbox, error) {
	// name-addr       =   [display-name] angle-addr
	if _, err := tryParseCFWS(p); err != nil {
		return nil, err
	}

	// Only has angle-addr component.
	if p.Check(rfcparser.TokenTypeLess) {
		route, address, err := parseAngleAddrWithRoute(p)
		if err != nil {
			return nil, err
		}

		return &parsedMailbox{route: route, address: address}, nil
	}

	displayName, err := parseDisplayName(p)
	if err != nil {
		return nil, err
	}

	route, address, err := parseAngleAddrWithRoute(p)
	if err != nil {
		return nil, err
	}

	return &parsedMailbox{name: displayName, route: route, address: address}, nil
}

func parseAngleAddr(p *rfcparser.Parser) (string, error) {
	_, addr, err := parseAngleAddrWithRoute(p)

	return addr, err
}

func parseAngleAddrWithRoute(p *rfcparser.Parser) (string, string, error) {
	// angle-addr      =   [CFWS] "<" addr-spec ">" [CFWS] /
	//                        obs-angle-addr
	//
	//      obs-angle-addr  =   [CFWS] "<" obs-route addr-spec ">" [CFWS]
	//
	//      obs-route       =   obs-domain-list ":"
	//
	//      obs-domain-list =   *(CFWS / ",") "@" domain
	//                          *("," [CFWS] ["@" domain])
	//
	// This version has been extended so that add-rspec is optional
	if _, err := tryParseCFWS(p); err != nil {
		return "", "", err
	}

	if err := p.Consume(rfcparser.TokenTypeLess, "expected < for angle-addr start"); err != nil {
		return "", "", err
	}

	if ok, err := p.Matches(rfcparser.TokenTypeGreater); err != nil {
		return "", "", err
	} else if ok {
		return "", "", nil
	}

	for {
		if ok, err := tryParseCFWS(p); err != nil {
			return "", "", err
		} else if !ok {
			if ok, err := p.Matches(rfcparser.TokenTypeComma); err != nil {
				return "", "", err
			} else if !ok {
				break
			}
		}
	}

	var route []string

	if ok, err := p.Matches(rfcparser.TokenTypeAt); err != nil {
		return "", "", err
	} else if ok {
		domain, err := parseDomain(p)
		if err != nil {
			return "", "", err
		}

		route = append(route, "@"+domain)

		for {
			if ok, err := p.Matches(rfcparser.TokenTypeComma); err != nil {
				return "", "", err
			} else if !ok {
				break
			}

			if _, err := tryParseCFWS(p); err != nil {
				return "", "", err
			}

			if ok, err := p.Matches(rfcparser.TokenTypeAt); err != nil {
				return "", "", err
			} else if ok {
				domain, err := parseDomain(p)
				if err != nil {
					return "", "", err
				}

				route = append(route, "@"+domain)
			}
		}

		if err := p.Consume(rfcparser.TokenTypeColon, "expected ':' for obs-route end"); err != nil {
			return "", "", err
		}
	}

	addr, err := parseAddrSpec(p)
	if err != nil {
		return "", "", err
	}

	if err := p.Consume(rfcparser.TokenTypeGreater, "expected > for angle-addr end"); err != nil {
		return "", "", err
	}

	if _, err := tryParseCFWS(p); err != nil {
		return "", "", err
	}

	return strings.Join(route, ","), addr, nil
}

// lastComment returns the text of the last comment in b, outside quoted strings.
func lastComment(b []byte) string {
	var comment, current []byte

	var depth int

	var quoted bool

	for i := 0; i < len(b); i++ {
		c := b[i]

		switch {
		case c == '\\' && (quoted || depth > 0) && i+1 < len(b):
			i++

			if depth > 0 {
				current = append(current, b[i])
			}

		case quoted:
			quoted = c != '"'

		case depth == 0 && c == '"':
			quoted = true

		case c == '(':
			if depth == 0 {
				current = current[:0]
			} else {
				current = append(current, c)
			}

			depth++

		case c == ')' && depth > 0:
			depth--

			if depth == 0 {
				comment = append(comment[:0], current...)
			} else {
				current = append(current, c)
			}

		case depth > 0:
			current = append(current, c)
		}
	}

	text := strings.Join(strings.Fields(string(comment)), " ")

	decoder := mime.WordDecoder{CharsetReader: CharsetReader}
	if decoded, err := decoder.DecodeHeader(text); err == nil {
		return decoded
	}

	return text
}

func parseDisplayName(p *rfcparser.Parser) (string, error) {
	// display-name    =   phrase
	phrase, err := parsePhrase(p)
	if err != nil {
		return "", err
	}

	return joinWithSpacingRules(phrase), nil
}

func parseAddrSpec(p *rfcparser.Parser) (string, error) {
	//     addr-spec       =   local-part "@" domain
	// This version adds an option port extension : COLON ATOM
	localPart, err := parseLocalPart(p)
	if err != nil {
		return "", err
	}

	if err := p.Consume(rfcparser.TokenTypeAt, "expected @ after local-part"); err != nil {
		return "", err
	}

	domain, err := parseDomain(p)
	if err != nil {
		return "", err
	}

	if ok, err := p.Matches(rfcparser.TokenTypeColon); err != nil {
		return "", err
	} else if ok {
		port, err := parseAtom(p)
		if err != nil {
			return "", err
		}

		return localPart + "@" + domain + ":" + port.String.Value, nil
	}

	return localPart + "@" + domain, nil
}

func parseLocalPart(p *rfcparser.Parser) (string, error) {
	// nolint:dupword
	//     local-part      =   dot-atom / quoted-string / obs-local-part
	// 	   obs-local-part  =   word *("." word)
	//     word            =   atom / quoted-string
	// ^ above rule can be relaxed into just the last part, dot-atom just
	// Local part extended
	var words []parserString

	{
		word, err := parseWord(p)
		if err != nil {
			return "", err
		}

		words = append(words, word)
	}

	for {
		if ok, err := p.Matches(rfcparser.TokenTypePeriod); err != nil {
			return "", err
		} else if !ok {
			break
		}

		words = append(words, parserString{
			String: rfcparser.String{
				Value:  ".",
				Offset: p.PreviousToken().Offset,
			},
			Type: parserStringTypeUnspaced,
		})

		word, err := parseWord(p)
		if err != nil {
			return "", err
		}

		words = append(words, word)
	}

	return joinWithSpacingRules(words), nil
}

func parseDomain(p *rfcparser.Parser) (string, error) {
	//     domain          =   dot-atom / domain-literal / obs-domain
	//
	//     obs-domain      =   atom *("." atom)
	//
	if _, err := tryParseCFWS(p); err != nil {
		return "", err
	}

	if ok, err := p.Matches(rfcparser.TokenTypeLBracket); err != nil {
		return "", err
	} else if ok {
		return parseDomainLiteral(p)
	}

	// obs-domain can be seen as a more restrictive dot-atom so we just use that rule instead.
	dotAtom, err := parseDotAtom(p)
	if err != nil {
		return "", err
	}

	return dotAtom.Value, nil
}

func parseDomainLiteral(p *rfcparser.Parser) (string, error) {
	//     domain-literal  =   [CFWS] "[" *([FWS] dtext) [FWS] "]" [CFWS]
	//
	// [CFWS] and "[" consumed before entry
	//
	result := []byte{'['}

	for {
		if _, err := tryParseFWS(p); err != nil {
			return "", err
		}

		if ok, err := p.MatchesWith(isDText); err != nil {
			return "", err
		} else if !ok {
			break
		}

		result = append(result, p.PreviousToken().Value)
	}

	if _, err := tryParseFWS(p); err != nil {
		return "", err
	}

	if err := p.Consume(rfcparser.TokenTypeRBracket, "expecetd ] for domain-literal end"); err != nil {
		return "", err
	}

	result = append(result, ']')

	if _, err := tryParseCFWS(p); err != nil {
		return "", err
	}

	return string(result), nil
}

func isDText(tokenType rfcparser.TokenType) bool {
	//     dtext           =   %d33-90 /          ; Printable US-ASCII
	//                         %d94-126 /         ;  characters not including
	//                         obs-dtext          ;  "[", "]", or "\"
	//
	//     obs-dtext       =   obs-NO-WS-CTL / quoted-pair // <- we have not included this
	//
	if rfcparser.IsCTL(tokenType) ||
		tokenType == rfcparser.TokenTypeLBracket ||
		tokenType == rfcparser.TokenTypeRBracket ||
		tokenType == rfcparser.TokenTypeBackslash ||
		tokenType == rfcparser.TokenTypeEOF {
		return false
	}

	return true
}

func joinWithSpacingRules(v []parserString) string {
	var result strings.Builder
	result.WriteString(v[0].String.Value)

	prevStrType := v[0].Type

	for i := 1; i < len(v); i++ {
		curStrType := v[i].Type

		if prevStrType == parserStringTypeEncoded {
			if curStrType == parserStringTypeOther {
				result.WriteString(" ")
			}
		} else if prevStrType != parserStringTypeUnspaced {
			if curStrType != parserStringTypeUnspaced {
				result.WriteString(" ")
			}
		}

		prevStrType = curStrType

		result.WriteString(v[i].String.Value)
	}

	return result.String()
}
