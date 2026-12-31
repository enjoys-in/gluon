package session

import (
	"context"
	"errors"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/contexts"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/state"
	"github.com/emersion/go-imap/utf7"
)

// ErrGmailExtensionDisabled is returned for X-GM-EXT-1 commands when X-GM-EXT-1 is not offered.
var ErrGmailExtensionDisabled = errors.New("X-GM-EXT-1 extension is not enabled")

// EnableGmailExtension makes the session offer the Gmail X-GM-EXT-1 extension, before and after login.
func (s *Session) EnableGmailExtension() {
	s.gmailExtension = true

	s.addCapability(imap.XGMEXT1)
}

// gmailLabelsFetchContext checks a FETCH of the X-GM-EXT-1 attributes, and marks the context so that the labels are
// sent the way the client reads mailbox names.
func (s *Session) gmailLabelsFetchContext(ctx context.Context, cmd *command.Fetch) (context.Context, error) {
	var utf8 bool

	for _, attribute := range cmd.Attributes {
		switch attribute.(type) {
		case *command.FetchAttributeGmailLabels:
			utf8 = s.utf8MailboxNames()

		case *command.FetchAttributeGmailMsgID, *command.FetchAttributeGmailThrID:

		default:
			continue
		}

		if !s.gmailExtension {
			return ctx, ErrGmailExtensionDisabled
		}
	}

	if utf8 {
		return contexts.AsUTF8Accept(ctx), nil
	}

	return ctx, nil
}

// decodeGmailLabelsSearchKeys checks the X-GM-EXT-1 search keys, including nested ones, and converts the labels of the
// X-GM-LABELS keys to UTF-8 in place.
func (s *Session) decodeGmailLabelsSearchKeys(keys []command.SearchKey) error {
	for _, key := range keys {
		switch key := key.(type) {
		case *command.SearchKeyGmailLabels:
			if !s.gmailExtension {
				return ErrGmailExtensionDisabled
			}

			key.Value = s.gmailLabelToUTF8(key.Value)

		case *command.SearchKeyGmailMsgID, *command.SearchKeyGmailThrID:
			if !s.gmailExtension {
				return ErrGmailExtensionDisabled
			}

		case *command.SearchKeyNot:
			if err := s.decodeGmailLabelsSearchKeys([]command.SearchKey{key.Key}); err != nil {
				return err
			}

		case *command.SearchKeyOr:
			if err := s.decodeGmailLabelsSearchKeys([]command.SearchKey{key.Key1, key.Key2}); err != nil {
				return err
			}

		case *command.SearchKeyList:
			if err := s.decodeGmailLabelsSearchKeys(key.Keys); err != nil {
				return err
			}
		}
	}

	return nil
}

// gmailLabelToUTF8 converts a label from how the client writes it, like a mailbox name. A label that is not valid
// modified UTF-7, such as "R&D" from a client that does not encode labels, is taken as it is.
func (s *Session) gmailLabelToUTF8(label string) string {
	if s.utf8MailboxNames() {
		return label
	}

	if decoded, err := utf7.Encoding.NewDecoder().String(label); err == nil {
		return decoded
	}

	return label
}

// handleStoreGmailLabels handles STORE X-GM-LABELS. It sends no FETCH response for the labels; with UNCHANGEDSINCE,
// the messages that passed the check get one with their mod-sequence, which the label change leaves as it was.
func (s *Session) handleStoreGmailLabels(ctx context.Context, tag string, cmd *command.Store, mailbox *state.Mailbox, ch chan response.Response) (response.Response, error) {
	if !s.gmailExtension {
		return response.Bad(tag).WithError(ErrGmailExtensionDisabled), nil
	}

	if cmd.UnchangedSince != nil {
		if err := s.enableCondStore(ctx, ch, contexts.IsUID(ctx)); err != nil {
			return response.Bad(tag).WithError(err), nil
		}
	}

	labels := make([]string, 0, len(cmd.Flags))
	for _, label := range cmd.Flags {
		labels = append(labels, s.gmailLabelToUTF8(label))
	}

	seqSet, limit := s.limitSeqSet(ctx, mailbox, cmd.SeqSet, false)

	result, err := mailbox.StoreGmailLabels(ctx, seqSet, cmd.Action, labels, cmd.UnchangedSince)
	if errors.Is(err, state.ErrNoSuchMessage) {
		return response.Bad(tag).WithError(err), nil
	} else if err != nil {
		return nil, err
	}

	if err := flush(ctx, mailbox, contexts.IsUID(ctx) && s.state.CondStoreEnabled(), ch); err != nil {
		return nil, err
	}

	items := withItem(nil, limit)

	for _, res := range mailbox.UnchangedResponses(result.Unchanged, true) {
		ch <- res
	}

	if len(result.Rejected) > 0 {
		for _, res := range mailbox.RejectionResponses(result.Rejected, true) {
			ch <- res
		}

		items = append(items, modifiedItem(ctx, result.Rejected))
	} else if mailbox.ExpungeIssued() {
		items = append(items, response.ItemExpungeIssued())
	}

	return response.Ok(tag).
		WithItems(items...).
		WithMessage(okMessage(ctx)), nil
}
