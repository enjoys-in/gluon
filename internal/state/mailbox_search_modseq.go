package state

import (
	"context"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/contexts"
)

// HighestModSeqOf returns the highest mod-sequence of the given messages: sequence numbers, or UIDs in a UID context.
// It is capped like the mod-sequences Search reports.
func (m *Mailbox) HighestModSeqOf(ctx context.Context, ids ...uint32) imap.ModSeq {
	limit, capped := m.state.heldBackModSeqLimit()

	var highest imap.ModSeq

	for _, id := range ids {
		var (
			msg snapMsgWithSeq
			ok  bool
		)

		if contexts.IsUID(ctx) {
			msg, ok = m.snap.messages.getWithUID(imap.UID(id))
		} else {
			msg, ok = m.snap.messages.getWithSeqID(imap.SeqID(id))
		}

		if !ok {
			continue
		}

		modSeq := msg.modSeq
		if capped {
			modSeq = min(modSeq, limit)
		}

		highest = max(highest, modSeq)
	}

	return highest
}
