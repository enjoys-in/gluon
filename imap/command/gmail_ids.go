package command

import (
	"fmt"
	"math"

	"github.com/ProtonMail/gluon/rfcparser"
)

// FetchAttributeGmailMsgID asks for the Gmail message ID of the message (X-GM-EXT-1).
type FetchAttributeGmailMsgID struct{}

func (f FetchAttributeGmailMsgID) String() string {
	return "X-GM-MSGID"
}

// FetchAttributeGmailThrID asks for the Gmail thread ID of the message (X-GM-EXT-1).
type FetchAttributeGmailThrID struct{}

func (f FetchAttributeGmailThrID) String() string {
	return "X-GM-THRID"
}

// SearchKeyGmailMsgID matches the message with the given Gmail message ID (X-GM-EXT-1).
type SearchKeyGmailMsgID struct {
	Value uint64
}

func (s SearchKeyGmailMsgID) String() string {
	return fmt.Sprintf("X-GM-MSGID %v", s.Value)
}

func (s SearchKeyGmailMsgID) SanitizedString() string {
	return s.String()
}

// SearchKeyGmailThrID matches the messages of the Gmail thread with the given ID (X-GM-EXT-1).
type SearchKeyGmailThrID struct {
	Value uint64
}

func (s SearchKeyGmailThrID) String() string {
	return fmt.Sprintf("X-GM-THRID %v", s.Value)
}

func (s SearchKeyGmailThrID) SanitizedString() string {
	return s.String()
}

func parseGmailID(p *rfcparser.Parser, name string) (uint64, error) {
	// gm-id = 1*DIGIT ; unsigned 64-bit
	if err := p.Consume(rfcparser.TokenTypeSP, "expected space"); err != nil {
		return 0, err
	}

	return parseUint64Limited(p, math.MaxUint64, name)
}
