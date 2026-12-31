package command

import (
	"fmt"
	"strings"

	"github.com/ProtonMail/gluon/rfcparser"
)

// NotifyEvent is an event of a NOTIFY SET event group (RFC 5465). FetchAttributes are those of MessageNew.
type NotifyEvent struct {
	Name            string
	FetchAttributes []FetchAttribute
}

// NotifyEventGroup is one "(filter-mailboxes events)" of NOTIFY SET. Filter is lower case. No events stands for NONE.
type NotifyEventGroup struct {
	Filter    string
	Mailboxes []string
	Events    []NotifyEvent
}

type Notify struct {
	None   bool
	Status bool
	Groups []NotifyEventGroup
}

func (n Notify) String() string {
	if n.None {
		return "NOTIFY NONE"
	}

	return fmt.Sprintf("NOTIFY SET status=%v %v", n.Status, n.Groups)
}

func (n Notify) SanitizedString() string {
	return n.String()
}

type NotifyCommandParser struct{}

func (NotifyCommandParser) FromParser(p *rfcparser.Parser) (Payload, error) {
	// notify          = "NOTIFY" SP (notify-set / notify-none)
	if err := p.Consume(rfcparser.TokenTypeSP, "expected space after command"); err != nil {
		return nil, err
	}

	kind, err := p.ParseAtom()
	if err != nil {
		return nil, err
	}

	switch strings.ToLower(kind) {
	case "none":
		// notify-none     = "NONE"
		return &Notify{None: true}, nil

	case "set":
		return parseNotifySet(p)

	default:
		return nil, p.MakeError("expected SET or NONE")
	}
}

func parseNotifySet(p *rfcparser.Parser) (Payload, error) {
	// notify-set      = "SET" [status-indicator] SP event-groups
	// status-indicator = SP "STATUS"
	// event-groups    = event-group *(SP event-group)
	var cmd Notify

	if err := p.Consume(rfcparser.TokenTypeSP, "expected space after SET"); err != nil {
		return nil, err
	}

	if !p.Check(rfcparser.TokenTypeLParen) {
		if err := p.ConsumeBytesFold('S', 'T', 'A', 'T', 'U', 'S'); err != nil {
			return nil, err
		}

		if err := p.Consume(rfcparser.TokenTypeSP, "expected space after STATUS"); err != nil {
			return nil, err
		}

		cmd.Status = true
	}

	for first := true; first || p.Check(rfcparser.TokenTypeSP); first = false {
		if !first {
			if err := p.Consume(rfcparser.TokenTypeSP, "expected space between event groups"); err != nil {
				return nil, err
			}
		}

		group, err := parseNotifyEventGroup(p)
		if err != nil {
			return nil, err
		}

		cmd.Groups = append(cmd.Groups, group)
	}

	return &cmd, nil
}

func parseNotifyEventGroup(p *rfcparser.Parser) (NotifyEventGroup, error) {
	// event-group     = "(" filter-mailboxes SP events ")"
	// filter-mailboxes = "selected" / "selected-delayed" / "inboxes" / "personal" / "subscribed" /
	//                    ( "subtree" SP one-or-more-mailbox ) / ( "mailboxes" SP one-or-more-mailbox )
	var group NotifyEventGroup

	if err := p.Consume(rfcparser.TokenTypeLParen, "expected ( for event group"); err != nil {
		return group, err
	}

	filter, err := p.ParseAtom()
	if err != nil {
		return group, err
	}

	group.Filter = strings.ToLower(filter)

	if err := p.Consume(rfcparser.TokenTypeSP, "expected space after mailbox filter"); err != nil {
		return group, err
	}

	switch group.Filter {
	case "selected", "selected-delayed", "inboxes", "personal", "subscribed":

	case "subtree", "mailboxes":
		if group.Mailboxes, err = parseOneOrMoreMailbox(p); err != nil {
			return group, err
		}

		if err := p.Consume(rfcparser.TokenTypeSP, "expected space after mailboxes"); err != nil {
			return group, err
		}

	default:
		return group, p.MakeError("unknown mailbox filter")
	}

	if group.Events, err = parseNotifyEvents(p); err != nil {
		return group, err
	}

	return group, p.Consume(rfcparser.TokenTypeRParen, "expected ) for event group")
}

func parseOneOrMoreMailbox(p *rfcparser.Parser) ([]string, error) {
	// one-or-more-mailbox = mailbox / many-mailboxes
	// many-mailboxes  = "(" mailbox *(SP mailbox) ")"
	if !p.Check(rfcparser.TokenTypeLParen) {
		mailbox, err := ParseMailbox(p)
		if err != nil {
			return nil, err
		}

		return []string{mailbox.Value}, nil
	}

	if err := p.Consume(rfcparser.TokenTypeLParen, "expected ( for mailbox list"); err != nil {
		return nil, err
	}

	var mailboxes []string

	for first := true; first || p.Check(rfcparser.TokenTypeSP); first = false {
		if !first {
			if err := p.Consume(rfcparser.TokenTypeSP, "expected space between mailboxes"); err != nil {
				return nil, err
			}
		}

		mailbox, err := ParseMailbox(p)
		if err != nil {
			return nil, err
		}

		mailboxes = append(mailboxes, mailbox.Value)
	}

	return mailboxes, p.Consume(rfcparser.TokenTypeRParen, "expected ) for mailbox list")
}

func parseNotifyEvents(p *rfcparser.Parser) ([]NotifyEvent, error) {
	// events          = ( "(" event *(SP event) ")" ) / "NONE"
	// message-event   = ( "MessageNew" [SP "(" fetch-att *(SP fetch-att) ")" ] ) / "MessageExpunge" / "FlagChange" /
	//                   "AnnotationChange"
	// event           = message-event / mailbox-event / user-event / event-ext
	if !p.Check(rfcparser.TokenTypeLParen) {
		if err := p.ConsumeBytesFold('N', 'O', 'N', 'E'); err != nil {
			return nil, err
		}

		return nil, nil
	}

	if err := p.Consume(rfcparser.TokenTypeLParen, "expected ( for events"); err != nil {
		return nil, err
	}

	var events []NotifyEvent

	for {
		name, err := p.ParseAtom()
		if err != nil {
			return nil, err
		}

		event := NotifyEvent{Name: name}

		if p.Check(rfcparser.TokenTypeRParen) {
			events = append(events, event)
			break
		}

		if err := p.Consume(rfcparser.TokenTypeSP, "expected space between events"); err != nil {
			return nil, err
		}

		if !strings.EqualFold(name, "MessageNew") || !p.Check(rfcparser.TokenTypeLParen) {
			events = append(events, event)
			continue
		}

		if event.FetchAttributes, err = parseFetchAttributes(p); err != nil {
			return nil, err
		}

		events = append(events, event)

		if p.Check(rfcparser.TokenTypeRParen) {
			break
		}

		if err := p.Consume(rfcparser.TokenTypeSP, "expected space between events"); err != nil {
			return nil, err
		}
	}

	return events, p.Consume(rfcparser.TokenTypeRParen, "expected ) for events")
}
