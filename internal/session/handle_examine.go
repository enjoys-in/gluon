package session

import (
	"context"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/state"
	"github.com/ProtonMail/gluon/profiling"
)

func (s *Session) handleExamine(ctx context.Context, tag string, cmd *command.Examine, ch chan response.Response) error {
	profiling.Start(ctx, profiling.CmdTypeExamine)
	defer profiling.Stop(ctx, profiling.CmdTypeExamine)

	if err := s.checkSelectParams(tag, cmd.CondStore, cmd.QResync != nil); err != nil {
		return err
	}

	nameUTF8, err := s.decodeMailboxName(cmd.Mailbox)
	if err != nil {
		return err
	}

	rights, err := s.selectRights(ctx, tag, nameUTF8)
	if err != nil {
		return err
	}

	if err := s.state.Examine(ctx, nameUTF8, func(mailbox *state.Mailbox) error {
		flags, err := mailbox.Flags(ctx)
		if err != nil {
			return err
		}

		permFlags, err := mailbox.PermanentFlags(ctx)
		if err != nil {
			return err
		}

		uidNext, err := mailbox.UIDNext(ctx)
		if err != nil {
			return err
		}

		// A server that offers CONDSTORE has to tell the client that the previous mailbox was closed (RFC 7162 section 3.2.11),
		// and so does IMAP4rev2 (RFC 9051 section 6.3.2).
		if mailbox.ClosedPrevious() && (s.condStoreAvailable || s.IMAP4rev2()) {
			ch <- response.Ok().WithItems(response.ItemClosed()).WithMessage("Previous mailbox closed")
		}

		ch <- response.Flags().WithFlags(flags)
		ch <- response.Exists().WithCount(imap.SeqID(uint32(mailbox.Count())))
		ch <- response.Recent().WithCount(uint32(mailbox.GetMessagesWithFlagCount(imap.FlagRecent)))
		ch <- response.Ok().WithItems(response.ItemPermanentFlags(mailbox.AnnouncePermanentFlags(s.withoutRecentFlag(s.permanentFlags(rights, permFlags))))).WithMessage("Flags permitted")
		ch <- response.Ok().WithItems(response.ItemUIDNext(uidNext)).WithMessage("Predicted next UID")
		ch <- response.Ok().WithItems(response.ItemUIDValidity(mailbox.UIDValidity())).WithMessage("UIDs valid")
		ch <- response.Ok().WithItems(response.ItemMailboxID(mailbox.ObjectID())).WithMessage("Mailbox ID")

		// UNSEEN gives a message sequence number, which a client that enabled UIDONLY does not get (RFC 9586). IMAP4rev2
		// removed it (RFC 9051 appendix E).
		if unseen, ok := mailbox.GetFirstMessageWithoutFlag(imap.FlagSeen); ok && !s.uidOnly.Load() && !s.IMAP4rev2() {
			ch <- response.Ok().WithItems(response.ItemUnseen(uint32(unseen.Seq))).WithMessage("Unseen messages")
		}

		if s.state.CondStoreEnabled() {
			highestModSeq, err := mailbox.HighestModSeq(ctx)
			if err != nil {
				return err
			}

			ch <- response.Ok().WithItems(highestModSeqItem(highestModSeq)).WithMessage("Highest")
		}

		if cmd.QResync != nil {
			// The responses follow the HIGHESTMODSEQ and precede the tagged OK (RFC 7162 section 3.2.5).
			responses, err := mailbox.QResync(ctx, cmd.QResync)
			if err != nil {
				return err
			}

			for _, res := range responses {
				ch <- res
			}
		}

		return nil
	}); err != nil {
		return err
	}

	s.selectedRights = rights

	if err := s.sendSelectedList(ctx, nameUTF8, ch); err != nil {
		return err
	}

	ch <- response.Ok(tag).WithItems(response.ItemReadOnly()).WithMessage("EXAMINE")

	return nil
}
