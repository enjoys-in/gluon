package session

import (
	"context"
	"errors"
	"strings"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/state"
	"golang.org/x/text/unicode/norm"
)

var ErrMailboxNameNotNFC = errors.New("mailbox name is not in Unicode Normalization Form C")

// IMAP4rev2 tells whether the client has enabled IMAP4rev2 (RFC 9051). The responses then leave out what RFC 9051
// removed from IMAP4rev1.
func (s *Session) IMAP4rev2() bool {
	return s.imap4rev2.Load()
}

// utf8MailboxNames tells whether mailbox names are UTF-8 in both directions: after UTF8=ACCEPT (RFC 6855) or
// IMAP4rev2 (RFC 9051 section 5.1).
func (s *Session) utf8MailboxNames() bool {
	return s.utf8Enabled || s.IMAP4rev2()
}

// withoutRecentFlag leaves out \Recent, which IMAP4rev2 removed.
func (s *Session) withoutRecentFlag(flags imap.FlagSet) imap.FlagSet {
	if !s.IMAP4rev2() {
		return flags
	}

	return flags.Remove(imap.FlagRecent)
}

// checkNewMailboxName refuses to create a UTF-8 mailbox name that is not Net-Unicode (RFC 9051 section 5.1).
func (s *Session) checkNewMailboxName(tag, nameUTF8 string) error {
	if !s.IMAP4rev2() || norm.NFC.IsNormalString(nameUTF8) {
		return nil
	}

	return response.No(tag).WithError(ErrMailboxNameNotNFC).WithItems(response.ItemCannot())
}

// imap4rev2ResponseCode returns the response code RFC 9051 section 7.1 has for an error, if any.
func imap4rev2ResponseCode(err error) (response.Item, bool) {
	switch {
	case errors.Is(err, state.ErrExistingMailbox), errors.Is(err, ErrCreateInbox):
		return response.ItemAlreadyExists(), true

	case errors.Is(err, state.ErrNoSuchMailbox):
		return response.ItemNonExistent(), true

	case errors.Is(err, ErrDeleteInbox),
		errors.Is(err, state.ErrMailboxNameBeginsWithSeparator),
		errors.Is(err, state.ErrMailboxNameAdjacentSeparator),
		errors.Is(err, state.ErrOperationNotAllowed),
		errors.Is(err, connector.ErrOperationNotAllowed):
		return response.ItemCannot(), true

	case errors.Is(err, connector.ErrOverQuota):
		return response.ItemOverQuota(), true
	}

	return nil, false
}

// noResponse is the tagged NO for an error, with its response code once IMAP4rev2 is enabled.
func (s *Session) noResponse(tag string, err error) response.Response {
	res := response.No(tag).WithError(err)

	if s.IMAP4rev2() {
		if item, ok := imap4rev2ResponseCode(err); ok {
			res = res.WithItems(item)
		}
	}

	return res
}

// sendSelectedList sends the LIST response that SELECT and EXAMINE have to send once IMAP4rev2 is enabled (RFC 9051
// section 6.3.2).
func (s *Session) sendSelectedList(ctx context.Context, nameUTF8 string, ch chan response.Response) error {
	if !s.IMAP4rev2() {
		return nil
	}

	return s.state.ListExtended(ctx, "", []string{nameUTF8}, state.ListOptions{ReturnSubscribed: true}, func(matches []state.Match) error {
		for _, match := range matches {
			if match.Name != nameUTF8 && !(strings.EqualFold(nameUTF8, imap.Inbox) && match.Name == imap.Inbox) {
				continue
			}

			name, err := s.mailboxNameFromUTF8(match.Name)
			if err != nil {
				return err
			}

			ch <- response.List().WithName(name).WithDelimiter(match.Delimiter).WithAttributes(match.Atts)
		}

		return nil
	})
}
