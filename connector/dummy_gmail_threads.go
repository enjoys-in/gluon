package connector

import (
	"context"
	"slices"
	"strings"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/rfc822"
)

var _ GmailThreadConnector = (*Dummy)(nil)

// GetGmailThreadIDs threads the messages the way Gmail does: a message is in the thread of the oldest message it
// refers to with References or In-Reply-To, and the thread ID is the X-GM-MSGID of that message. A thread ID set
// with SetGmailThreadID comes first.
func (conn *Dummy) GetGmailThreadIDs(_ context.Context, messageIDs []imap.MessageID) (map[imap.MessageID]uint64, error) {
	return conn.state.getGmailThreadIDs(messageIDs), nil
}

// SetGmailThreadID gives the message the thread ID.
func (conn *Dummy) SetGmailThreadID(messageID imap.MessageID, threadID uint64) {
	conn.state.lock.Lock()
	defer conn.state.lock.Unlock()

	if conn.state.gmailThreadIDs == nil {
		conn.state.gmailThreadIDs = make(map[imap.MessageID]uint64)
	}

	conn.state.gmailThreadIDs[messageID] = threadID
}

func (state *dummyState) getGmailThreadIDs(messageIDs []imap.MessageID) map[imap.MessageID]uint64 {
	state.lock.RLock()
	defer state.lock.RUnlock()

	var (
		byHeaderID = make(map[string]imap.MessageID, len(state.messages))
		refs       = make(map[imap.MessageID][]string, len(state.messages))
	)

	for messageID, message := range state.messages {
		headerID, messageRefs := message.threadHeaders()

		// Messages appended twice share a Message-ID: the smallest ID is taken so that the answer does not change.
		if other, ok := byHeaderID[headerID]; headerID != "" && (!ok || messageID < other) {
			byHeaderID[headerID] = messageID
		}

		refs[messageID] = messageRefs
	}

	threadIDs := make(map[imap.MessageID]uint64, len(messageIDs))

	for _, messageID := range messageIDs {
		if _, ok := state.messages[messageID]; !ok {
			continue
		}

		if threadID, ok := state.gmailThreadIDs[messageID]; ok {
			threadIDs[messageID] = threadID
			continue
		}

		root, seen := messageID, []imap.MessageID{messageID}

		for {
			parent, ok := firstKnownRef(refs[root], byHeaderID, seen)
			if !ok {
				break
			}

			root, seen = parent, append(seen, parent)
		}

		threadIDs[messageID] = imap.GmailMessageID(root)
	}

	return threadIDs
}

// firstKnownRef returns the first message referred to that is known and not already seen.
func firstKnownRef(refs []string, byHeaderID map[string]imap.MessageID, seen []imap.MessageID) (imap.MessageID, bool) {
	for _, ref := range refs {
		if messageID, ok := byHeaderID[ref]; ok && !slices.Contains(seen, messageID) {
			return messageID, true
		}
	}

	return "", false
}

// threadHeaders returns the Message-ID of the message and the IDs it refers to, oldest first: References, then
// In-Reply-To.
func (message *dummyMessage) threadHeaders() (string, []string) {
	headerBytes, _ := rfc822.Split(message.literal)

	header, err := rfc822.NewHeader(headerBytes)
	if err != nil {
		return "", nil
	}

	var headerID string

	if ids := angleAddrs(header.Get("Message-Id")); len(ids) > 0 {
		headerID = ids[0]
	}

	return headerID, append(angleAddrs(header.Get("References")), angleAddrs(header.Get("In-Reply-To"))...)
}

// angleAddrs returns the "<...>" parts of the value.
func angleAddrs(value string) []string {
	var addrs []string

	for {
		start := strings.IndexByte(value, '<')
		if start < 0 {
			return addrs
		}

		end := strings.IndexByte(value[start:], '>')
		if end < 0 {
			return addrs
		}

		addrs = append(addrs, value[start:start+end+1])
		value = value[start+end+1:]
	}
}
