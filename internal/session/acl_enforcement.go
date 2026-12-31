package session

import (
	"context"
	"errors"
	"strings"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/state"
)

// writeRights are the rights of which the user needs one for SELECT to open the mailbox read-write (RFC 4314).
const writeRights = "iestw"

// EnableACLEnforcement makes the session check the user's rights on a mailbox before a command uses it (RFC 4314
// section 4).
func (s *Session) EnableACLEnforcement() {
	s.aclEnforcement = true
}

// checkACL answers NO [NOPERM] to a command on a mailbox the user lacks the rights for, and drops the flags of an
// APPEND the user may not set. A mailbox that does not exist is left to the command.
func (s *Session) checkACL(ctx context.Context, tag string, cmd command.Payload) error {
	switch cmd := cmd.(type) {
	case *command.Status:
		return s.checkRights(ctx, tag, cmd.Mailbox, "r")

	case *command.Create:
		return s.checkParentRights(ctx, tag, cmd.Mailbox)

	case *command.Delete:
		return s.checkRights(ctx, tag, cmd.Mailbox, "x")

	case *command.Rename:
		if err := s.checkRights(ctx, tag, cmd.From, "x"); err != nil {
			return err
		}

		return s.checkParentRights(ctx, tag, cmd.To)

	case *command.Append:
		return s.checkAppendRights(ctx, tag, cmd)

	case *command.SetACL:
		return s.checkACLRights(ctx, tag, cmd.Mailbox, "a")

	case *command.DeleteACL:
		return s.checkACLRights(ctx, tag, cmd.Mailbox, "a")

	case *command.GetACL:
		return s.checkACLRights(ctx, tag, cmd.Mailbox, "a")

	case *command.ListRights:
		return s.checkACLRights(ctx, tag, cmd.Mailbox, "a")

	case *command.MyRights:
		return s.checkACLRights(ctx, tag, cmd.Mailbox, "")
	}

	return nil
}

// checkSelectedACL answers NO [NOPERM] to a command the user's rights on the selected mailbox, or on the mailbox it
// copies or moves messages to, do not allow, and drops the flags of a STORE the user may not change. It returns the
// mailbox the command works on: FETCH does not set \Seen for a user without the "s" right. A read-only mailbox is
// left to the command.
func (s *Session) checkSelectedACL(ctx context.Context, tag string, cmd command.Payload, mailbox *state.Mailbox) (*state.Mailbox, error) {
	if uid, ok := cmd.(*command.UID); ok {
		cmd = uid.Command
	}

	if _, ok := cmd.(*command.Fetch); ok && !hasRights(s.selectedRights, "s") {
		return mailbox.WithoutImplicitSeen(), nil
	}

	if mailbox.ReadOnly() {
		return mailbox, nil
	}

	switch cmd := cmd.(type) {
	case *command.Store:
		return mailbox, s.checkStoreRights(tag, cmd)

	case *command.Expunge, *command.UIDExpunge:
		if !hasRights(s.selectedRights, "e") {
			return nil, noPermission(tag)
		}

	case *command.Copy:
		return mailbox, s.checkRights(ctx, tag, cmd.Mailbox, "i")

	case *command.Move:
		// MOVE needs the rights of COPY, STORE \Deleted and EXPUNGE (RFC 6851).
		if !hasRights(s.selectedRights, "te") {
			return nil, noPermission(tag)
		}

		return mailbox, s.checkRights(ctx, tag, cmd.Mailbox, "i")
	}

	return mailbox, nil
}

// selectRights returns the user's rights on the mailbox to select, which needs the "r" right.
func (s *Session) selectRights(ctx context.Context, tag, nameUTF8 string) (string, error) {
	rights, ok, err := s.mailboxRights(ctx, nameUTF8)
	if err != nil {
		return "", err
	} else if !ok {
		return imap.ACLRights, nil
	}

	if !hasRights(rights, "r") {
		return "", noPermission(tag)
	}

	return rights, nil
}

// permanentFlags keeps the flags the user may change in the mailbox.
func (s *Session) permanentFlags(rights string, flags imap.FlagSet) imap.FlagSet {
	if !s.aclEnforcement {
		return flags
	}

	return imap.NewFlagSetFromSlice(permittedFlags(rights, flags.ToSlice()))
}

// mayExpunge reports whether CLOSE expunges the selected mailbox: without the "e" right it only closes it.
func (s *Session) mayExpunge() bool {
	return !s.aclEnforcement || hasRights(s.selectedRights, "e")
}

// mayRead reports whether LIST may return the STATUS of the mailbox.
func (s *Session) mayRead(ctx context.Context, nameUTF8 string) (bool, error) {
	rights, ok, err := s.mailboxRights(ctx, nameUTF8)
	if err != nil || !ok {
		return ok, err
	}

	return hasRights(rights, "r"), nil
}

// mailboxRights returns the user's rights on the mailbox, every right when they are not enforced, and false if the
// mailbox does not exist.
func (s *Session) mailboxRights(ctx context.Context, nameUTF8 string) (string, bool, error) {
	if !s.aclEnforcement {
		return imap.ACLRights, true, nil
	}

	rights, err := s.state.MailboxRights(ctx, nameUTF8)
	if errors.Is(err, state.ErrNoSuchMailbox) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}

	return rights, true, nil
}

func (s *Session) checkRights(ctx context.Context, tag, mailbox, wanted string) error {
	nameUTF8, err := s.decodeMailboxName(mailbox)
	if err != nil {
		return err
	}

	rights, ok, err := s.mailboxRights(ctx, nameUTF8)
	if err != nil || !ok {
		return err
	}

	if !hasRights(rights, wanted) {
		return noPermission(tag)
	}

	return nil
}

// checkParentRights checks the "k" right on the nearest existing mailbox above a mailbox to create. Mailboxes at the
// top of the hierarchy can always be created.
func (s *Session) checkParentRights(ctx context.Context, tag, mailbox string) error {
	nameUTF8, err := s.decodeMailboxName(mailbox)
	if err != nil {
		return err
	}

	rights, ok, err := s.state.ParentRights(ctx, nameUTF8)
	if err != nil || !ok {
		return err
	}

	if !hasRights(rights, "k") {
		return noPermission(tag)
	}

	return nil
}

// checkACLRights checks the rights to read or change the access control list of a mailbox. MYRIGHTS needs any right
// that reveals the mailbox. A user who may not list the mailbox learns nothing about it (RFC 4314 section 6).
func (s *Session) checkACLRights(ctx context.Context, tag, mailbox, wanted string) error {
	nameUTF8, err := s.decodeMailboxName(mailbox)
	if err != nil {
		return err
	}

	rights, ok, err := s.mailboxRights(ctx, nameUTF8)
	if err != nil || !ok {
		return err
	}

	if wanted == "" && strings.ContainsAny(rights, "lrikxa") || wanted != "" && hasRights(rights, wanted) {
		return nil
	}

	if !hasRights(rights, "l") {
		return state.ErrNoSuchMailbox
	}

	return noPermission(tag)
}

// checkAppendRights checks the "i" right on the mailbox to append to and drops the flags the user may not set: RFC
// 4314 section 4 does not let the APPEND fail for them.
func (s *Session) checkAppendRights(ctx context.Context, tag string, cmd *command.Append) error {
	nameUTF8, err := s.decodeMailboxName(cmd.Mailbox)
	if err != nil {
		return err
	}

	rights, ok, err := s.mailboxRights(ctx, nameUTF8)
	if err != nil || !ok {
		return err
	}

	if !hasRights(rights, "i") {
		return noPermission(tag)
	}

	cmd.Flags = permittedFlags(rights, cmd.Flags)

	for i := range cmd.More {
		cmd.More[i].Flags = permittedFlags(rights, cmd.More[i].Flags)
	}

	return nil
}

// checkStoreRights drops the flags of a STORE the user may not change and fails only if none is left (RFC 4314
// section 4). Replacing the flags can change any flag, so it needs every flag right. Gmail labels are like keywords,
// whatever their names: changing them needs "w".
func (s *Session) checkStoreRights(tag string, cmd *command.Store) error {
	if cmd.DataItem == command.StoreDataItemGmailLabels {
		if !hasRights(s.selectedRights, "w") {
			return noPermission(tag)
		}

		return nil
	}

	if cmd.Action == command.StoreActionSetFlags {
		if !hasRights(s.selectedRights, "stw") {
			return noPermission(tag)
		}

		return nil
	}

	flags := permittedFlags(s.selectedRights, cmd.Flags)
	if len(flags) == 0 && len(cmd.Flags) > 0 {
		return noPermission(tag)
	}

	cmd.Flags = flags

	return nil
}

// permittedFlags keeps the flags the rights let the user change: \Seen needs "s", \Deleted needs "t" and any other
// flag "w".
func permittedFlags(rights string, flags []string) []string {
	permitted := make([]string, 0, len(flags))

	for _, flag := range flags {
		right := "w"

		if strings.EqualFold(flag, imap.FlagSeen) {
			right = "s"
		} else if strings.EqualFold(flag, imap.FlagDeleted) {
			right = "t"
		}

		if hasRights(rights, right) {
			permitted = append(permitted, flag)
		}
	}

	return permitted
}

// hasRights reports whether the rights hold every wanted right.
func hasRights(rights, wanted string) bool {
	for _, right := range wanted {
		if !strings.ContainsRune(rights, right) {
			return false
		}
	}

	return true
}

func noPermission(tag string) error {
	return response.No(tag).WithError(ErrNoPermission).WithItems(response.ItemNoPerm())
}
