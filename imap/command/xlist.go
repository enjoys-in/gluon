package command

import (
	"fmt"

	"github.com/ProtonMail/gluon/rfcparser"
)

// XList is Gmail's XLIST command: LIST with Gmail's names for the special-use attributes.
type XList struct {
	Mailbox     string
	ListMailbox string
}

func (l XList) String() string {
	return fmt.Sprintf("XLIST '%v' '%v'", l.Mailbox, l.ListMailbox)
}

func (l XList) SanitizedString() string {
	return l.String()
}

type XListCommandParser struct{}

func (XListCommandParser) FromParser(p *rfcparser.Parser) (Payload, error) {
	// xlist           = "XLIST" SP mailbox SP list-mailbox
	if err := p.Consume(rfcparser.TokenTypeSP, "expected space after command"); err != nil {
		return nil, err
	}

	mailbox, err := ParseMailbox(p)
	if err != nil {
		return nil, err
	}

	if err := p.Consume(rfcparser.TokenTypeSP, "expected space after mailbox"); err != nil {
		return nil, err
	}

	listMailbox, err := parseListMailbox(p)
	if err != nil {
		return nil, err
	}

	return &XList{
		Mailbox:     mailbox.Value,
		ListMailbox: listMailbox.Value,
	}, nil
}
