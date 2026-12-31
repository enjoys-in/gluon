package session

import (
	"context"
	"fmt"
	"strings"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/state"
)

var xlistAttributes = map[string]string{
	imap.AttrAll:     `\AllMail`,
	imap.AttrJunk:    `\Spam`,
	imap.AttrFlagged: `\Starred`,
}

// EnableXList offers Gmail's XLIST command.
func (s *Session) EnableXList() {
	s.xlist = true

	s.addCapability(imap.XLIST)
}

func (s *Session) handleXList(ctx context.Context, tag string, cmd *command.XList, ch chan response.Response) error {
	if !s.xlist {
		return response.Bad(tag).WithError(ErrUnknownCommand)
	}

	nameUTF8, err := s.decodeMailboxName(cmd.ListMailbox)
	if err != nil {
		ch <- response.Ok(tag).WithMessage("XLIST")
		return nil
	}

	return s.state.List(ctx, cmd.Mailbox, nameUTF8, false, func(matches map[string]state.Match) error {
		for _, match := range matches {
			name, err := s.mailboxNameFromUTF8(match.Name)
			if err != nil {
				return fmt.Errorf("failed to convert name to utf7")
			}

			select {
			case ch <- response.List().
				WithXList().
				WithName(name).
				WithDelimiter(match.Delimiter).
				WithAttributes(gmailAttributes(match.Name, match.Atts)):

			case <-ctx.Done():
				return ctx.Err()
			}
		}

		ch <- response.Ok(tag).WithMessage("XLIST")

		return nil
	})
}

func gmailAttributes(name string, atts imap.FlagSet) imap.FlagSet {
	res := atts.Clone()

	for att, gmail := range xlistAttributes {
		if res.Contains(att) {
			res.RemoveFromSelf(att)
			res.AddToSelf(gmail)
		}
	}

	if strings.EqualFold(name, imap.Inbox) {
		res.AddToSelf(`\Inbox`)
	}

	return res
}
