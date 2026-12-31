package state

import (
	"context"
	"fmt"
	"slices"

	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/contexts"
	"github.com/ProtonMail/gluon/internal/ids"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/bradenaw/juniper/xslices"
)

// StoreGmailLabels adds, removes or replaces the Gmail labels of the messages (X-GM-EXT-1). The connector keeps the
// labels and Gluon stores nothing for them, so a label change does not raise the mod-sequence of a message. With
// unchangedSince, the messages whose mod-sequence is greater are rejected as in Store (RFC 7162 section 3.1.3).
func (m *Mailbox) StoreGmailLabels(
	ctx context.Context,
	seqSet []command.SeqRange,
	action command.StoreAction,
	labels []string,
	unchangedSince *imap.ModSeq,
) (StoreResult, error) {
	messages, err := m.snap.getMessagesInRange(ctx, seqSet)
	if err != nil {
		return StoreResult{}, err
	}

	var result StoreResult

	if err := stateDBWrite(ctx, m.state, func(ctx context.Context, tx db.Transaction) ([]Update, error) {
		result = StoreResult{}

		toStore := messages

		var modSeqsBefore map[imap.InternalMessageID]imap.ModSeq

		if unchangedSince != nil {
			var err error

			toStore, result.Rejected, modSeqsBefore, err = m.filterUnchangedSince(ctx, tx, messages, *unchangedSince)
			if err != nil {
				return nil, err
			}

			if len(toStore) == 0 {
				return nil, nil
			}
		}

		updates, err := m.state.actionStoreGmailLabels(ctx, tx, toStore, action, labels)
		if err != nil {
			return nil, err
		}

		if unchangedSince != nil {
			if result.Unchanged, err = m.unchangedMessages(ctx, tx, toStore, modSeqsBefore); err != nil {
				return nil, err
			}
		}

		return updates, nil
	}); err != nil {
		return StoreResult{}, err
	}

	return result, nil
}

func (state *State) actionStoreGmailLabels(
	ctx context.Context,
	tx db.Transaction,
	messages []snapMsgWithSeq,
	action command.StoreAction,
	labels []string,
) ([]Update, error) {
	messageIDs := xslices.Map(xslices.Filter(messages, func(msg snapMsgWithSeq) bool {
		return !ids.IsRecoveredRemoteMessageID(msg.ID.RemoteID)
	}), func(msg snapMsgWithSeq) imap.MessageID {
		return msg.ID.RemoteID
	})

	if len(messageIDs) == 0 {
		return nil, nil
	}

	switch action {
	case command.StoreActionAddFlags:
		return state.setGmailLabels(ctx, tx, messageIDs, labels, true)

	case command.StoreActionRemFlags:
		return state.setGmailLabels(ctx, tx, messageIDs, labels, false)

	case command.StoreActionSetFlags:
		return state.replaceGmailLabels(ctx, tx, messageIDs, labels)

	default:
		return nil, fmt.Errorf("unknown label action")
	}
}

func (state *State) setGmailLabels(ctx context.Context, tx db.Transaction, messageIDs []imap.MessageID, labels []string, add bool) ([]Update, error) {
	if len(labels) == 0 {
		return nil, nil
	}

	return state.user.GetRemote().SetGmailLabels(ctx, tx, messageIDs, labels, add)
}

// replaceGmailLabels gives the messages exactly the given labels. The labels are added before the others are removed,
// so that a failure leaves a message with too many labels rather than too few.
func (state *State) replaceGmailLabels(ctx context.Context, tx db.Transaction, messageIDs []imap.MessageID, labels []string) ([]Update, error) {
	surplus := make(map[string][]imap.MessageID)

	for _, messageID := range messageIDs {
		current, err := state.user.GetRemote().GetGmailLabels(ctx, messageID)
		if err != nil {
			return nil, err
		}

		for _, label := range current {
			if !slices.Contains(labels, label) {
				surplus[label] = append(surplus[label], messageID)
			}
		}
	}

	updates, err := state.setGmailLabels(ctx, tx, messageIDs, labels, true)
	if err != nil {
		return nil, err
	}

	toRemove := make([]string, 0, len(surplus))
	for label := range surplus {
		toRemove = append(toRemove, label)
	}

	slices.Sort(toRemove)

	for _, label := range toRemove {
		removed, err := state.setGmailLabels(ctx, tx, surplus[label], []string{label}, false)
		if err != nil {
			return nil, err
		}

		updates = append(updates, removed...)
	}

	return updates, nil
}

func fetchGmailLabels(ctx context.Context, m *Mailbox) func(snapMsgWithSeq, *db.Message, *fetchContext) (response.Item, error) {
	utf8 := contexts.IsUTF8Accept(ctx)

	return func(msg snapMsgWithSeq, _ *db.Message, _ *fetchContext) (response.Item, error) {
		if ids.IsRecoveredRemoteMessageID(msg.ID.RemoteID) {
			return response.ItemGmailLabels(nil).WithUTF8(utf8), nil
		}

		// A failure is reported rather than taken for no labels: a client that skips labelled messages would take
		// them up again.
		labels, err := m.state.user.GetRemote().GetGmailLabels(ctx, msg.ID.RemoteID)
		if err != nil {
			return nil, err
		}

		return response.ItemGmailLabels(labels).WithUTF8(utf8), nil
	}
}

// buildSearchOpGmailLabels matches the messages in the mailbox the connector keeps for the label. It reads which
// messages these are from the database once, instead of asking the connector for every message.
func buildSearchOpGmailLabels(ctx context.Context, m *Mailbox, key *command.SearchKeyGmailLabels) (*buildSearchOpResult, error) {
	mboxID, ok, err := m.state.user.GetRemote().GetGmailLabelMailboxID(ctx, key.Value)
	if err != nil {
		return nil, err
	}

	labelled := make(map[imap.InternalMessageID]struct{})

	if ok {
		// A failure must not be taken for no match: NOT X-GM-LABELS would then match every message.
		if err := stateDBRead(ctx, m.state, func(ctx context.Context, client db.ReadOnly) error {
			internalID, err := client.GetMailboxIDFromRemoteID(ctx, mboxID)
			if db.IsErrNotFound(err) {
				// The mailbox of the label has not reached Gluon yet, so no message here has the label.
				return nil
			} else if err != nil {
				return err
			}

			pairs, err := client.GetMailboxMessageIDPairs(ctx, internalID)
			if err != nil {
				return err
			}

			for _, pair := range pairs {
				labelled[pair.InternalID] = struct{}{}
			}

			return nil
		}); err != nil {
			return nil, err
		}
	}

	return newBuildSearchOpResult(func(s *searchData) (bool, error) {
		_, ok := labelled[s.message.ID.InternalID]
		return ok, nil
	}), nil
}
