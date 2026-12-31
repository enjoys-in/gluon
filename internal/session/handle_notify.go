package session

import (
	"context"
	"errors"
	"strings"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/contexts"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/state"
)

const defaultNotifyLimit = 10000

// notifyEvents are the events NOTIFY supports, as BADEVENT lists them. AnnotationChange is not: there is no ANNOTATE.
var notifyEvents = []struct {
	name  string
	event state.NotifyEvent
}{
	{"MessageNew", state.NotifyMessageNew},
	{"MessageExpunge", state.NotifyMessageExpunge},
	{"FlagChange", state.NotifyFlagChange},
	{"MailboxName", state.NotifyMailboxName},
	{"SubscriptionChange", state.NotifySubscriptionChange},
	{"MailboxMetadataChange", state.NotifyMailboxMetadataChange},
	{"ServerMetadataChange", state.NotifyServerMetadataChange},
}

var (
	ErrNotifySelectedTwice   = errors.New("only one of SELECTED and SELECTED-DELAYED can be given")
	ErrNotifySelectedEvents  = errors.New("SELECTED and SELECTED-DELAYED only take message events")
	ErrNotifyFetchAttributes = errors.New("fetch attributes are only allowed with SELECTED and SELECTED-DELAYED")
	ErrNotifyMessageEvents   = errors.New("MessageNew and MessageExpunge go together, and FlagChange needs both")
	ErrNotifyUnsupported     = errors.New("unsupported NOTIFY event")
)

// SetNotifyLimit sets how many changes the session keeps for NOTIFY before it answers NOTIFICATIONOVERFLOW.
func (s *Session) SetNotifyLimit(limit int) {
	s.notifyLimit = limit
}

func (s *Session) handleNotify(ctx context.Context, tag string, cmd *command.Notify, ch chan response.Response) error {
	if cmd.None {
		if _, err := s.state.SetNotify(ctx, nil, false); err != nil {
			return err
		}

		ch <- response.Ok(tag).WithMessage("NOTIFY")

		return nil
	}

	settings, err := s.notifySettings(ctx, tag, cmd)
	if err != nil {
		return err
	}

	mailboxes, err := s.state.SetNotify(ctx, settings, cmd.Status)
	if err != nil {
		return err
	}

	for _, mbox := range mailboxes {
		name, err := s.mailboxNameFromUTF8(mbox.Name)
		if err != nil {
			return err
		}

		if mbox.NoAccess {
			ch <- response.List().WithName(name).WithDelimiter(s.backend.GetDelimiter()).WithAttributes(imap.NewFlagSet(imap.AttrNoAccess))
		} else {
			// The STATUS of NOTIFY SET has HIGHESTMODSEQ for FlagChange once the server offers CONDSTORE (RFC 5465
			// section 3.1); later ones only once the client enabled it (section 5.1).
			modSeq := s.condStoreAvailable && mbox.Events&state.NotifyFlagChange != 0

			ch <- response.Status().WithMailbox(name).WithItems(s.notifyStatusItems(mbox.Status, modSeq)...)
		}
	}

	// NOTIFY SET implies a NOOP (RFC 5465 section 3.1).
	if s.state.IsSelected() {
		if err := s.state.Selected(ctx, func(mailbox *state.Mailbox) error {
			return flush(ctx, mailbox, true, ch)
		}); err != nil {
			return err
		}
	}

	ch <- response.Ok(tag).WithMessage("NOTIFY")

	return nil
}

func (s *Session) notifySettings(ctx context.Context, tag string, cmd *command.Notify) (*state.NotifySettings, error) {
	settings := &state.NotifySettings{Limit: s.notifyLimit}

	if settings.Limit == 0 {
		settings.Limit = defaultNotifyLimit
	}

	groups := make([]state.NotifyEvent, len(cmd.Groups))

	for i, group := range cmd.Groups {
		for _, event := range group.Events {
			idx := -1

			for j, known := range notifyEvents {
				if strings.EqualFold(event.Name, known.name) {
					idx = j
				}
			}

			if idx < 0 {
				names := make([]string, 0, len(notifyEvents))
				for _, known := range notifyEvents {
					names = append(names, known.name)
				}

				return nil, response.No(tag).WithError(ErrNotifyUnsupported).WithItems(response.ItemBadEvent(names...))
			}

			groups[i] |= notifyEvents[idx].event
		}
	}

	selectedSeen := false

	for i, group := range cmd.Groups {
		events := groups[i]

		if events&state.NotifyMessageEvents != 0 {
			hasNew, hasExpunge := events&state.NotifyMessageNew != 0, events&state.NotifyMessageExpunge != 0
			if hasNew != hasExpunge || !hasNew {
				return nil, response.Bad(tag).WithError(ErrNotifyMessageEvents)
			}
		}

		var fetchAttributes []command.FetchAttribute

		for _, event := range group.Events {
			fetchAttributes = append(fetchAttributes, event.FetchAttributes...)
		}

		filter := state.NotifyFilter{Events: events}

		switch group.Filter {
		case "selected", "selected-delayed":
			if selectedSeen {
				return nil, response.Bad(tag).WithError(ErrNotifySelectedTwice)
			}

			if events&^state.NotifyMessageEvents != 0 {
				return nil, response.Bad(tag).WithError(ErrNotifySelectedEvents)
			}

			selectedSeen = true
			settings.Selected = events
			settings.SelectedDelayed = group.Filter == "selected-delayed"
			settings.FetchAttributes = fetchAttributes

			continue

		case "inboxes", "personal":
			filter.Kind = state.NotifyPersonal

		case "subscribed":
			filter.Kind = state.NotifySubscribed

		case "subtree", "mailboxes":
			filter.Kind = state.NotifyMailboxes
			if group.Filter == "subtree" {
				filter.Kind = state.NotifySubtree
			}

			for _, mailbox := range group.Mailboxes {
				nameUTF8, err := s.decodeMailboxName(mailbox)
				if err != nil {
					return nil, response.Bad(tag).WithError(err)
				}

				filter.Mailboxes = append(filter.Mailboxes, nameUTF8)
			}
		}

		if len(fetchAttributes) > 0 {
			return nil, response.Bad(tag).WithError(ErrNotifyFetchAttributes)
		}

		settings.Filters = append(settings.Filters, filter)
	}

	notPersonal, err := s.notPersonalPrefixes(ctx)
	if err != nil {
		return nil, err
	}

	settings.NotPersonal = notPersonal

	return settings, nil
}

// notPersonalPrefixes returns the prefixes of the namespaces of other users and of shared mailboxes.
func (s *Session) notPersonalPrefixes(ctx context.Context) ([]string, error) {
	namespaces, err := s.state.Namespaces(ctx)
	if err != nil {
		return nil, err
	}

	var prefixes []string

	for _, kind := range [][2][]imap.Namespace{
		{namespaces.OtherUsers, s.namespaces.OtherUsers},
		{namespaces.Shared, s.namespaces.Shared},
	} {
		list := kind[0]
		if list == nil {
			list = kind[1]
		}

		for _, namespace := range list {
			prefixes = append(prefixes, namespace.Prefix)
		}
	}

	return prefixes, nil
}

func (s *Session) notifyStatusItems(status state.MailboxStatus, modSeq bool) []response.Item {
	items := []response.Item{
		response.ItemMessages(status.Messages),
		response.ItemUIDNext(status.UIDNext),
		response.ItemUIDValidity(status.UIDValidity),
		response.ItemUnseen(uint32(status.Unseen)),
	}

	if modSeq || s.state.CondStoreEnabled() {
		items = append(items, highestModSeqItem(status.HighestModSeq))
	}

	return items
}

// notifyCommandDone sends what NOTIFY asks for after a command. A command of the client that changed the mailbox list
// is not reported, but the watched mailboxes have to be read again.
func (s *Session) notifyCommandDone(ctx context.Context, cmd command.Payload) error {
	if s.state == nil || !s.state.NotifyActive() {
		return nil
	}

	switch cmd.(type) {
	case *command.Create, *command.Delete, *command.Rename, *command.Subscribe, *command.Unsubscribe,
		*command.SetACL, *command.DeleteACL:
		s.state.NotifyMailboxesChanged()
	}

	return s.notifyFlush(ctx, false, func(res response.Response) error { return res.Send(s) })
}

// notifyFlush sends the changes NOTIFY asks for: those of the selected mailbox, unless IDLE sends them already, the
// attributes of new messages, and the changes of other mailboxes, with STATUS, LIST and METADATA responses.
func (s *Session) notifyFlush(ctx context.Context, idle bool, send func(response.Response) error) error {
	if s.state == nil || !s.state.NotifyActive() {
		return nil
	}

	if err := s.state.ApplyQueuedUpdates(ctx); err != nil {
		return err
	}

	if !idle {
		res, err := s.state.NotifyFlushSelected(ctx)
		if err != nil {
			return err
		}

		for _, res := range res {
			if err := send(res); err != nil {
				return err
			}
		}
	}

	changes, err := s.state.NotifyChanges(ctx)
	if err != nil {
		return err
	}

	if changes.Overflow {
		return send(response.Ok().WithItems(response.ItemNotificationOverflow()).WithMessage("NOTIFY is off, too many changes"))
	}

	if uids, attributes := s.state.NotifyNewMessages(); len(uids) > 0 {
		if err := s.notifyFetch(ctx, uids, attributes, send); err != nil {
			return err
		}
	}

	for _, list := range changes.Lists {
		name, err := s.mailboxNameFromUTF8(list.Name)
		if err != nil {
			return err
		}

		res := response.List().WithName(name).WithDelimiter(list.Delimiter).WithAttributes(list.Attributes)

		if list.OldName != "" {
			oldName, err := s.mailboxNameFromUTF8(list.OldName)
			if err != nil {
				return err
			}

			res = res.WithOldName(oldName)
		}

		if err := send(res); err != nil {
			return err
		}
	}

	for _, mbox := range changes.Statuses {
		name, err := s.mailboxNameFromUTF8(mbox.Name)
		if err != nil {
			return err
		}

		if err := send(response.Status().WithMailbox(name).WithItems(s.notifyStatusItems(mbox.Status, false)...)); err != nil {
			return err
		}
	}

	for _, metadata := range changes.Metadata {
		name := metadata.Mailbox

		if name != "" {
			if name, err = s.mailboxNameFromUTF8(name); err != nil {
				return err
			}
		}

		if err := send(response.MetadataEntries(name, metadata.Entries)); err != nil {
			return err
		}
	}

	return nil
}

// notifyFetch sends the FETCH responses MessageNew asks for, for messages others added to the selected mailbox.
func (s *Session) notifyFetch(
	ctx context.Context,
	uids []imap.UID,
	attributes []command.FetchAttribute,
	send func(response.Response) error,
) error {
	seqSet := make([]command.SeqRange, 0, len(uids))

	for _, uid := range uids {
		seqSet = append(seqSet, command.SeqRange{Begin: command.SeqNum(uid), End: command.SeqNum(uid)})
	}

	ctx = contexts.AsUID(state.NewStateContext(ctx, s.state))

	ch := make(chan response.Response, len(uids))

	if err := s.state.Selected(ctx, func(mailbox *state.Mailbox) error {
		return mailbox.Fetch(ctx, &command.Fetch{SeqSet: seqSet, Attributes: attributes}, ch)
	}); err != nil {
		return err
	}

	close(ch)

	for res := range ch {
		if err := send(res); err != nil {
			return err
		}
	}

	return nil
}
