package connector

import (
	"context"
	"slices"

	"github.com/ProtonMail/gluon/imap"
	"github.com/google/uuid"
)

var _ GmailLabelConnector = (*Dummy)(nil)

// MarkMessagesWithGmailLabels keeps the labels of each message, and puts the labelled messages in a mailbox named
// after the label, the way Gmail shows its labels as mailboxes. The mailbox is created when the label is first used.
func (conn *Dummy) MarkMessagesWithGmailLabels(_ context.Context, _ IMAPStateWrite, messageIDs []imap.MessageID, labels []string, add bool) error {
	for _, label := range labels {
		var (
			mboxID imap.MailboxID
			ok     bool
		)

		if add {
			mbox, created, err := conn.state.getOrCreateGmailLabelMailbox(label)
			if err != nil {
				return err
			}

			if created {
				conn.pushUpdate(imap.NewMailboxCreated(mbox))
			}

			mboxID, ok = mbox.ID, true
		} else {
			mboxID, ok = conn.state.getGmailLabelMailboxID(label)
		}

		if !ok {
			continue
		}

		for _, messageID := range messageIDs {
			if err := conn.state.setGmailLabel(messageID, label, mboxID, add); err != nil {
				return err
			}

			conn.pushUpdate(imap.NewMessageMailboxesUpdated(
				messageID,
				conn.state.getMailboxIDs(messageID),
				conn.state.getMessageFlags(messageID),
			))
		}
	}

	return nil
}

func (conn *Dummy) GetGmailLabels(_ context.Context, messageID imap.MessageID) ([]string, error) {
	return conn.state.getGmailLabels(messageID), nil
}

func (conn *Dummy) GetGmailLabelMailboxID(_ context.Context, label string) (imap.MailboxID, bool) {
	return conn.state.getGmailLabelMailboxID(label)
}

func (state *dummyState) getGmailLabelMailboxID(label string) (imap.MailboxID, bool) {
	state.lock.RLock()
	defer state.lock.RUnlock()

	return state.gmailLabelMailboxIDLocked(label)
}

func (state *dummyState) gmailLabelMailboxIDLocked(label string) (imap.MailboxID, bool) {
	mboxID, ok := state.gmailLabelMailboxes[label]
	if !ok {
		return "", false
	}

	if _, ok := state.mailboxes[mboxID]; !ok {
		return "", false
	}

	return mboxID, true
}

// getOrCreateGmailLabelMailbox returns the mailbox of the label. A label without one takes the mailbox of the same
// name, or a new one if there is none. A folder cannot hold a label: a message can only be in one folder.
func (state *dummyState) getOrCreateGmailLabelMailbox(label string) (imap.Mailbox, bool, error) {
	state.lock.Lock()
	defer state.lock.Unlock()

	if mboxID, ok := state.gmailLabelMailboxIDLocked(label); ok {
		return state.toMailbox(mboxID), false, nil
	}

	if state.gmailLabelMailboxes == nil {
		state.gmailLabelMailboxes = make(map[string]imap.MailboxID)
	}

	for mboxID, mbox := range state.mailboxes {
		if !slices.Equal(mbox.mboxName, []string{label}) {
			continue
		}

		if mbox.exclusive {
			return imap.Mailbox{}, false, ErrOperationNotAllowed
		}

		state.gmailLabelMailboxes[label] = mboxID

		return state.toMailbox(mboxID), false, nil
	}

	mboxID := imap.MailboxID(uuid.NewString())

	state.mailboxes[mboxID] = &dummyMailbox{mboxName: []string{label}}
	state.gmailLabelMailboxes[label] = mboxID

	return state.toMailbox(mboxID), true, nil
}

func (state *dummyState) setGmailLabel(messageID imap.MessageID, label string, mboxID imap.MailboxID, add bool) error {
	state.lock.Lock()
	defer state.lock.Unlock()

	msg, ok := state.messages[messageID]
	if !ok {
		return ErrNoSuchMessage
	}

	if !add {
		delete(msg.gmailLabels, label)
		delete(msg.mboxIDs, mboxID)

		return nil
	}

	if msg.gmailLabels == nil {
		msg.gmailLabels = make(map[string]struct{})
	}

	msg.gmailLabels[label] = struct{}{}
	msg.mboxIDs[mboxID] = struct{}{}

	return nil
}

// getGmailLabels returns the labels of the message that it is still in the mailbox of: taking a message out of that
// mailbox, or deleting the mailbox, takes the label away.
func (state *dummyState) getGmailLabels(messageID imap.MessageID) []string {
	state.lock.RLock()
	defer state.lock.RUnlock()

	msg, ok := state.messages[messageID]
	if !ok {
		return nil
	}

	var labels []string

	for label := range msg.gmailLabels {
		if mboxID, ok := state.gmailLabelMailboxIDLocked(label); ok {
			if _, ok := msg.mboxIDs[mboxID]; ok {
				labels = append(labels, label)
			}
		}
	}

	slices.Sort(labels)

	return labels
}
