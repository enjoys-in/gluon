package session

import (
	"context"
	"errors"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/contexts"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/state"
	"github.com/ProtonMail/gluon/observability"
	"github.com/ProtonMail/gluon/observability/metrics"
	"github.com/ProtonMail/gluon/profiling"
)

func (s *Session) handleMove(ctx context.Context, tag string, cmd *command.Move, mailbox *state.Mailbox, ch chan response.Response) (response.Response, error) {
	if contexts.IsUID(ctx) {
		profiling.Start(ctx, profiling.CmdTypeUIDMove)
		defer profiling.Stop(ctx, profiling.CmdTypeUIDMove)
	} else {
		profiling.Start(ctx, profiling.CmdTypeMove)
		defer profiling.Stop(ctx, profiling.CmdTypeMove)
	}

	nameUTF8, err := s.decodeMailboxName(cmd.Mailbox)
	if err != nil {
		return nil, err
	}

	if mailbox.ReadOnly() {
		return nil, ErrReadOnly
	}

	seqSet, limit := s.limitSeqSet(ctx, mailbox, cmd.SeqSet, false)

	item, err := mailbox.Move(ctx, seqSet, nameUTF8)
	if errors.Is(err, state.ErrNoSuchMessage) {
		return response.Bad(tag).WithError(err), nil
	} else if errors.Is(err, state.ErrNoSuchMailbox) {
		return response.No(tag).WithError(err).WithItems(response.ItemTryCreate()), nil
	} else if errors.Is(err, connector.ErrOverQuota) {
		return response.No(tag).WithError(err).WithItems(response.ItemOverQuota()), nil
	} else if err != nil {
		observability.AddMessageRelatedMetric(ctx, metrics.GenerateFailedToMoveMessagesFromMailboxMetric())
		return nil, err
	}

	if item != nil {
		ch <- response.Ok().WithItems(item).WithMessage("Moved UIDs")
	}

	issued := mailbox.ExpungeIssued()

	if err := flush(ctx, mailbox, true, ch); err != nil {
		return nil, err
	}

	items, err := s.highestModSeqAfterExpunge(ctx, mailbox, issued)
	if err != nil {
		return nil, err
	}

	return response.Ok(tag).WithItems(withLimitItem(items, limit, ch)...).WithMessage(okMessage(ctx)), nil
}
