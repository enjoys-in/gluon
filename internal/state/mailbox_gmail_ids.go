package state

import (
	"context"
	"sync"

	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/ids"
	"github.com/ProtonMail/gluon/internal/response"
)

func fetchGmailMsgID(msg snapMsgWithSeq, _ *db.Message, _ *fetchContext) (response.Item, error) {
	return response.ItemGmailMsgID(imap.GmailMessageID(msg.ID.RemoteID)), nil
}

// fetchGmailThrID asks the connector for the threads of all the fetched messages at once, when the first one is
// fetched: by then, messages holds the messages left after CHANGEDSINCE.
func fetchGmailThrID(ctx context.Context, m *Mailbox, messages *[]snapMsgWithSeq) func(snapMsgWithSeq, *db.Message, *fetchContext) (response.Item, error) {
	threadIDs := sync.OnceValues(func() (map[imap.MessageID]uint64, error) {
		return m.state.gmailThreadIDs(ctx, *messages)
	})

	return func(msg snapMsgWithSeq, _ *db.Message, _ *fetchContext) (response.Item, error) {
		threadIDs, err := threadIDs()
		if err != nil {
			return nil, err
		}

		return response.ItemGmailThrID(gmailThreadID(threadIDs, msg.ID.RemoteID)), nil
	}
}

func buildSearchOpGmailMsgID(key *command.SearchKeyGmailMsgID) (*buildSearchOpResult, error) {
	return newBuildSearchOpResult(func(s *searchData) (bool, error) {
		return imap.GmailMessageID(s.message.ID.RemoteID) == key.Value, nil
	}), nil
}

// buildSearchOpGmailThrID asks the connector for the threads of every message in the mailbox at once, instead of once
// for every message. A failure is reported: NOT X-GM-THRID would otherwise match every message.
func buildSearchOpGmailThrID(ctx context.Context, m *Mailbox, key *command.SearchKeyGmailThrID) (*buildSearchOpResult, error) {
	threadIDs, err := m.state.gmailThreadIDs(ctx, m.snap.getAllMessages())
	if err != nil {
		return nil, err
	}

	return newBuildSearchOpResult(func(s *searchData) (bool, error) {
		return gmailThreadID(threadIDs, s.message.ID.RemoteID) == key.Value, nil
	}), nil
}

func (state *State) gmailThreadIDs(ctx context.Context, messages []snapMsgWithSeq) (map[imap.MessageID]uint64, error) {
	messageIDs := make([]imap.MessageID, 0, len(messages))

	for _, msg := range messages {
		if !ids.IsRecoveredRemoteMessageID(msg.ID.RemoteID) {
			messageIDs = append(messageIDs, msg.ID.RemoteID)
		}
	}

	if len(messageIDs) == 0 {
		return nil, nil
	}

	return state.user.GetRemote().GetGmailThreadIDs(ctx, messageIDs)
}

// gmailThreadID is the X-GM-THRID of the message: the thread the connector gives it, or else its X-GM-MSGID.
func gmailThreadID(threadIDs map[imap.MessageID]uint64, messageID imap.MessageID) uint64 {
	if threadID, ok := threadIDs[messageID]; ok {
		return threadID
	}

	return imap.GmailMessageID(messageID)
}
