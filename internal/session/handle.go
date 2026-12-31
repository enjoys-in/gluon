package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/session/cmdwatcher"
	"github.com/ProtonMail/gluon/internal/state"
	"github.com/ProtonMail/gluon/logging"
)

func (s *Session) handleOther(
	ctx context.Context,
	tag string,
	cmd command.Payload,
	trackCommand cmdwatcher.TrackCommandFn,
) <-chan response.Response {
	resCh := make(chan response.Response, 8)

	s.handleWG.Go(func() {
		logging.DoAnnotated(state.NewStateContext(ctx, s.state), func(ctx context.Context) {
			cleanupTracked := trackCommand(cmd.SanitizedString())
			defer close(resCh)
			defer cleanupTracked()

			if err := s.handleCommand(ctx, tag, cmd, resCh); err != nil {
				s.log.WithError(err).WithField("cmd", cmd.SanitizedString()).Error("Command failed")
				if res, ok := response.FromError(err); ok {
					resCh <- res
				} else if errors.Is(err, ErrInvalidUTF8MailboxName) {
					resCh <- response.Bad(tag).WithError(err)
				} else {
					resCh <- response.No(tag).WithError(err)
				}
			}
		}, logging.Labels{
			"Action":    "Handling IMAP command",
			"SessionID": s.sessionID,
		})
	})

	return resCh
}

// handleCommand returns a response instance if a command needs to force an exit of the client.
func (s *Session) handleCommand(
	ctx context.Context,
	tag string,
	cmd command.Payload,
	ch chan response.Response,
) error {
	switch cmd.(type) {
	case
		*command.Capability,
		*command.IDGet,
		*command.IDSet,
		*command.Noop,
		*command.Unauthenticate:
		return s.handleAnyCommand(ctx, tag, cmd, ch)

	case
		*command.Login,
		*command.Authenticate,
		*command.AuthenticateBearer:
		return s.handleNotAuthenticatedCommand(ctx, tag, cmd, ch)

	case
		*command.Select,
		*command.Examine,
		*command.Create,
		*command.Delete,
		*command.Rename,
		*command.Subscribe,
		*command.Unsubscribe,
		*command.List,
		*command.LSub,
		*command.Status,
		*command.Append,
		*command.GetQuota,
		*command.GetQuotaRoot,
		*command.SetQuota,
		*command.SetACL,
		*command.DeleteACL,
		*command.GetACL,
		*command.ListRights,
		*command.MyRights,
		*command.SetMetadata,
		*command.GetMetadata,
		*command.Enable,
		*command.Namespace,
		*command.Notify,
		*command.XList:
		return s.handleAuthenticatedCommand(ctx, tag, cmd, ch)
	case
		*command.Check,
		*command.Close,
		*command.Expunge,
		*command.UIDExpunge,
		*command.Unselect,
		*command.Search,
		*command.Fetch,
		*command.Store,
		*command.Copy,
		*command.Move,
		*command.Sort,
		*command.Thread,
		*command.UIDBatches,
		*command.UID:
		return s.handleSelectedCommand(ctx, tag, cmd, ch)

	default:
		return fmt.Errorf("bad command")
	}
}

func (s *Session) handleAnyCommand(
	ctx context.Context,
	tag string,
	cmd command.Payload,
	ch chan response.Response,
) error {
	switch cmd := cmd.(type) {
	case *command.Capability:
		// 6.1.1 CAPABILITY Command
		return s.handleCapability(ctx, tag, cmd, ch)

	case *command.Noop:
		// 6.1.2 NOOP Command
		return s.handleNoop(ctx, tag, cmd, ch)

	case *command.IDSet:
		// RFC 2971 ID
		return s.handleIDSet(ctx, tag, cmd, ch)

	case *command.IDGet:
		// RFC 2971 ID
		return s.handleIDGet(ctx, tag, ch)

	case *command.Unauthenticate:
		// RFC 8437 UNAUTHENTICATE Command
		return s.handleUnauthenticate(ctx, tag, cmd, ch)

	default:
		return fmt.Errorf("bad command")
	}
}

func (s *Session) handleNotAuthenticatedCommand(
	ctx context.Context,
	tag string,
	cmd command.Payload,
	ch chan response.Response,
) error {
	switch cmd := cmd.(type) {
	case *command.Login:
		// 6.2.3. LOGIN Command
		return s.handleLogin(ctx, tag, cmd, ch)
	case *command.Authenticate:
		// 6.2.2 AUTHENTICATE Command we only support the PLAIN mechanism,
		// it's similar to LOGIN, so we simply handle the command as login
		return s.handleLogin(ctx, tag, (*command.Login)(cmd), ch)
	case *command.AuthenticateBearer:
		// RFC 7628 OAUTHBEARER and XOAUTH2
		return s.handleAuthenticateBearer(ctx, tag, cmd, ch)
	default:
		return fmt.Errorf("bad command")
	}
}

func (s *Session) handleAuthenticatedCommand(
	ctx context.Context,
	tag string,
	cmd command.Payload,
	ch chan response.Response,
) error {
	s.userLock.Lock()
	defer s.userLock.Unlock()

	if s.state == nil {
		return ErrNotAuthenticated
	}

	if s.aclEnforcement {
		if err := s.checkACL(ctx, tag, cmd); err != nil {
			return err
		}
	}

	switch cmd := cmd.(type) {
	case *command.Select:
		// 6.3.1. SELECT Command
		return s.handleSelect(ctx, tag, cmd, ch)

	case *command.Examine:
		// 6.3.2. EXAMINE Command
		return s.handleExamine(ctx, tag, cmd, ch)

	case *command.Create:
		// 6.3.3. CREATE Command
		return s.handleCreate(ctx, tag, cmd, ch)

	case *command.Delete:
		// 6.3.4. DELETE Command
		return s.handleDelete(ctx, tag, cmd, ch)

	case *command.Rename:
		// 6.3.5. RENAME Command
		return s.handleRename(ctx, tag, cmd, ch)

	case *command.Subscribe:
		// 6.3.6. SUBSCRIBE Command
		return s.handleSub(ctx, tag, cmd, ch)

	case *command.Unsubscribe:
		// 6.3.7. UNSUBSCRIBE Command
		return s.handleUnsub(ctx, tag, cmd, ch)

	case *command.List:
		// 6.3.8. LIST Command
		return s.handleList(ctx, tag, cmd, ch)

	case *command.XList:
		// Gmail XLIST
		return s.handleXList(ctx, tag, cmd, ch)

	case *command.LSub:
		// 6.3.9. Lsub Command
		return s.handleLsub(ctx, tag, cmd, ch)

	case *command.Status:
		// 6.3.10. STATUS Command
		return s.handleStatus(ctx, tag, cmd, ch)

	case *command.Append:
		// 6.3.11. APPEND Command
		return s.handleAppend(ctx, tag, cmd, ch)

	case *command.GetQuota:
		// RFC 2087 GETQUOTA Command
		return s.handleGetQuota(ctx, tag, cmd, ch)

	case *command.GetQuotaRoot:
		// RFC 2087 GETQUOTAROOT Command
		return s.handleGetQuotaRoot(ctx, tag, cmd, ch)

	case *command.SetQuota:
		// RFC 9208 SETQUOTA Command
		return s.handleSetQuota(ctx, tag, cmd, ch)

	case *command.SetACL:
		// RFC 4314 SETACL Command
		return s.handleSetACL(ctx, tag, cmd, ch)

	case *command.DeleteACL:
		// RFC 4314 DELETEACL Command
		return s.handleDeleteACL(ctx, tag, cmd, ch)

	case *command.GetACL:
		// RFC 4314 GETACL Command
		return s.handleGetACL(ctx, tag, cmd, ch)

	case *command.ListRights:
		// RFC 4314 LISTRIGHTS Command
		return s.handleListRights(ctx, tag, cmd, ch)

	case *command.MyRights:
		// RFC 4314 MYRIGHTS Command
		return s.handleMyRights(ctx, tag, cmd, ch)

	case *command.SetMetadata:
		// RFC 5464 SETMETADATA Command
		return s.handleSetMetadata(ctx, tag, cmd, ch)

	case *command.GetMetadata:
		// RFC 5464 GETMETADATA Command
		return s.handleGetMetadata(ctx, tag, cmd, ch)

	case *command.Enable:
		// RFC 5161 ENABLE Command
		return s.handleEnable(ctx, tag, cmd, ch)

	case *command.Namespace:
		// RFC 2342 NAMESPACE Command
		return s.handleNamespace(ctx, tag, cmd, ch)

	case *command.Notify:
		// RFC 5465 NOTIFY Command
		return s.handleNotify(ctx, tag, cmd, ch)

	default:
		return fmt.Errorf("bad command")
	}
}

func (s *Session) handleSelectedCommand(
	ctx context.Context,
	tag string,
	cmd command.Payload,
	ch chan response.Response,
) error {
	s.userLock.Lock()
	defer s.userLock.Unlock()

	if s.state == nil {
		return ErrNotAuthenticated
	}

	return s.state.Selected(ctx, func(mailbox *state.Mailbox) error {
		okResponse, err := s.handleWithMailbox(ctx, tag, cmd, mailbox, ch)

		// Allow state updates to be applied if the command failed. It might resolve
		// some invalid state problem.
		if flushErr := flush(ctx, mailbox, s.permitExpungeInUIDCommand(cmd), ch); flushErr != nil {
			if err != nil {
				return fmt.Errorf("%w (flush err:%v)", err, flushErr)
			}

			return flushErr
		}

		if err != nil {
			return err
		}

		ch <- okResponse

		return nil
	})
}

func (s *Session) handleWithMailbox(
	ctx context.Context,
	tag string,
	cmd command.Payload,
	mailbox *state.Mailbox,
	ch chan response.Response,
) (response.Response, error) {
	if s.uidOnly.Load() && usesSequenceNumbers(cmd) {
		return response.Bad(tag).WithItems(response.ItemUIDRequired()).WithError(ErrUIDRequired), nil
	}

	if s.aclEnforcement {
		var err error

		if mailbox, err = s.checkSelectedACL(ctx, tag, cmd, mailbox); err != nil {
			return nil, err
		}
	}

	switch cmd := cmd.(type) {
	case *command.Check:
		// 6.4.1. CHECK Command
		return s.handleCheck(ctx, tag, cmd, mailbox, ch)

	case *command.Close:
		// 6.4.2. CLOSE Command
		return s.handleClose(ctx, tag, cmd, mailbox, ch)

	case *command.Expunge:
		// 6.4.3. EXPUNGE Command
		return s.handleExpunge(ctx, tag, cmd, mailbox, ch)

	case *command.UIDExpunge:
		// RFC4315 UIDPLUS Extension
		return s.handleUIDExpunge(ctx, tag, cmd, mailbox, ch)

	case *command.Unselect:
		// RFC3691 UNSELECT Extension
		return s.handleUnselect(ctx, tag, cmd, mailbox, ch)

	case *command.Search:
		// 6.4.4. SEARCH Command
		return s.handleSearch(ctx, tag, cmd, mailbox, ch)

	case *command.Fetch:
		// 6.4.5. FETCH Command
		return s.handleFetch(ctx, tag, cmd, mailbox, ch)

	case *command.Store:
		// 6.4.6. STORE Command
		return s.handleStore(ctx, tag, cmd, mailbox, ch)

	case *command.Copy:
		// 6.4.7. COPY Command
		return s.handleCopy(ctx, tag, cmd, mailbox, ch)

	case *command.UID:
		// 6.4.8. UID Command
		return s.handleUID(ctx, tag, cmd, mailbox, ch)

	case *command.Move:
		// RFC6851 MOVE Command
		return s.handleMove(ctx, tag, cmd, mailbox, ch)

	case *command.Sort:
		// RFC5256 SORT Command
		return s.handleSort(ctx, tag, cmd, mailbox, ch)

	case *command.Thread:
		// RFC5256 THREAD Command
		return s.handleThread(ctx, tag, cmd, mailbox, ch)

	case *command.UIDBatches:
		// UIDBATCHES Command
		return s.handleUIDBatches(ctx, tag, cmd, mailbox, ch)

	default:
		return nil, fmt.Errorf("bad command")
	}
}

// permitExpungeInUIDCommand reports whether the responses to the command may include EXPUNGE or VANISHED. RFC 3501
// section 7.4.1 forbids them in the responses to FETCH, STORE and SEARCH, as the client could lose track of the
// message sequence numbers, but the UID variants of the commands are not affected. RFC 7162 section 3.2.10 allows them
// explicitly. This makes sure that the mod-sequence of a change is not reported before the removals with a lower one
// (RFC 7162 section 3.2), for instance in the FETCH response that every conditional UID STORE has to send. For
// clients that did not enable CONDSTORE the responses stay as they were.
func (s *Session) permitExpungeInUIDCommand(cmd command.Payload) bool {
	uid, ok := cmd.(*command.UID)
	if !ok || !s.state.CondStoreEnabled() {
		return false
	}

	switch uid.Command.(type) {
	case *command.Fetch, *command.Store, *command.Copy:
		return true

	default:
		return false
	}
}
