// Package session handles IMAP commands received from clients
// within a single IMAP session (one client connection).
package session

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ProtonMail/gluon/async"
	"github.com/ProtonMail/gluon/events"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/backend"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/session/cmdwatcher"
	"github.com/ProtonMail/gluon/internal/state"
	"github.com/ProtonMail/gluon/internal/unleash"
	"github.com/ProtonMail/gluon/profiling"
	"github.com/ProtonMail/gluon/reporter"
	"github.com/ProtonMail/gluon/rfcparser"
	"github.com/ProtonMail/gluon/version"
	"github.com/sirupsen/logrus"
)

const maxSessionError = 20

type Session struct {
	// conn is the underlying TCP connection to the client. It is wrapped by a buffered liner.
	conn net.Conn

	scanner        *rfcparser.Scanner
	inputCollector *command.InputCollector

	// backend provides access to the IMAP backend (including the database).
	backend *backend.Backend

	// state manages state of the authorized backend for this session.
	state *state.State

	// userLock protects the session's user object.
	userLock sync.Mutex

	// caps is the server's IMAP caps.
	caps []imap.Capability

	// capsLock protects the session's capabilities object.
	capsLock sync.Mutex

	// sessionID is this session's unique ID.
	sessionID int

	// eventCh is a channel on which the session should publish any events that occur.
	eventCh chan<- events.Event

	// loggers which can be set to log incoming and outgoing IMAP communications.
	inLogger, outLogger io.Writer

	// tlsConfig holds TLS information (used, for example, for STARTTLS).
	tlsConfig *tls.Config

	// idleBulkTime to control how often IDLE responses are sent. 0 means
	// immediate response with no response merging.
	idleBulkTime time.Duration

	// imapID holds the IMAP ID extension data for this client. This is necessary, since this information may arrive
	// before the client logs in or selects a mailbox.
	imapID imap.IMAPID

	// version is the version info of the Gluon server.
	version version.Info

	// cmdProfilerBuilder is used in profiling command execution.
	cmdProfilerBuilder profiling.CmdProfilerBuilder

	// handleWG is used to wait for all commands to finish before closing the session.
	handleWG async.WaitGroup

	/// errorCount error counter.
	errorCount int

	// disableIMAPAuthenticate disables the IMAP AUTHENTICATE command (client can then only authenticate using LOGIN).
	disableIMAPAuthenticate bool

	// bearerAuthentication lets AUTHENTICATE accept an OAuth 2.0 bearer token (OAUTHBEARER and XOAUTH2).
	bearerAuthentication bool

	// unauthenticateDisabled disables the IMAP UNAUTHENTICATE command.
	unauthenticateDisabled bool

	// appendValidationDisabled lets APPEND store messages that fail the RFC 5322 header checks.
	appendValidationDisabled bool

	// namespaces are the server's namespaces, which the connector can replace per user.
	namespaces imap.Namespaces

	// aclEnforcement makes commands check the user's rights on the mailboxes they use (RFC 4314).
	aclEnforcement bool

	// selectedRights holds the user's rights on the selected mailbox, read when it was selected.
	selectedRights string

	// uidOnly is set once the client has enabled UIDONLY: messages are then named by their UIDs only (RFC 9586).
	uidOnly atomic.Bool

	// messageLimit is the most messages one command processes (RFC 9738). Zero means no limit.
	messageLimit int

	// notifyLimit is the most changes kept for NOTIFY between two deliveries (RFC 5465). Zero is the default.
	notifyLimit int

	// copyFromReadOnly lets COPY copy messages out of a mailbox selected read-only.
	copyFromReadOnly bool

	// xlist offers Gmail's XLIST command.
	xlist bool

	// compressOffered offers COMPRESS=DEFLATE (RFC 4978). compressCh tells the command reader whether a COMPRESS
	// command turned compression on.
	compressOffered bool
	compressCh      chan bool

	// connReader buffers what is read from conn.
	connReader *bufio.Reader

	// loginRequiresTLS refuses LOGIN and AUTHENTICATE until the connection is encrypted (RFC 3501 6.2.3, RFC 8314).
	loginRequiresTLS bool

	// utf8Enabled is set once the client has enabled UTF8=ACCEPT: mailbox names are then UTF-8 in both directions.
	utf8Enabled bool

	// imap4rev2 is set once the client has enabled IMAP4rev2 (RFC 9051).
	imap4rev2 atomic.Bool

	// gmailExtension is true if the Gmail X-GM-EXT-1 extension is offered (X-GM-LABELS, X-GM-MSGID, X-GM-THRID).
	gmailExtension bool

	// panicHandler The panic handler.
	panicHandler async.PanicHandler

	// log The log for the session.
	log *logrus.Entry

	featureFlagProvider unleash.FeatureFlagValueProvider

	// condStoreAvailable is true if CONDSTORE and QRESYNC (RFC 7162) are offered to the client. ENABLE is always offered.
	// They are only offered together: clients like Horde_Imap_Client lose expunged messages if CONDSTORE is available
	// without QRESYNC, as they cannot learn about them from the mod-sequences alone.
	condStoreAvailable bool

	closeOnce sync.Once
}

func New(
	conn net.Conn,
	backend *backend.Backend,
	sessionID int,
	version version.Info,
	profiler profiling.CmdProfilerBuilder,
	eventCh chan<- events.Event,
	idleBulkTime time.Duration,
	disableIMAPAuthenticate bool,
	panicHandler async.PanicHandler,
	featureFlagProvider unleash.FeatureFlagValueProvider,
) *Session {
	connReader := bufio.NewReader(conn)
	inputCollector := command.NewInputCollector(connReader)
	scanner := rfcparser.NewScannerWithReader(inputCollector)

	caps := []imap.Capability{imap.IMAP4rev1, imap.IMAP4rev2, imap.UNSELECT, imap.UIDPLUS, imap.MOVE, imap.ID, imap.QUOTA, imap.SORT, imap.ThreadReferences, imap.ThreadOrderedSubject, imap.NAMESPACE, imap.CHILDREN, imap.SpecialUse, imap.ListExtended, imap.ListStatus, imap.ESEARCH, imap.LiteralPlus, imap.UNAUTHENTICATE, imap.StatusSize, imap.WITHIN, imap.ESORT, imap.SortDisplay, imap.SEARCHRES, imap.CreateSpecialUse, imap.MULTIAPPEND, imap.UIDBatches, imap.PREVIEW, imap.OBJECTID, imap.QUOTASET, imap.ACL, imap.ACLNewRights, imap.METADATA, imap.BINARY, imap.ENABLE, imap.UTF8Accept, imap.UIDOnly, imap.NOTIFY}

	if !featureFlagProvider.GetFlagValue(unleash.CapabilityKillSwitchMap[string(imap.IDLE)]) {
		caps = append(caps, imap.IDLE)
	}

	condStoreAvailable := !featureFlagProvider.GetFlagValue(unleash.CapabilityKillSwitchMap[string(imap.CONDSTORE)])
	if condStoreAvailable {
		caps = append(caps, imap.CONDSTORE, imap.QRESYNC)
	}

	if !disableIMAPAuthenticate {
		caps = append(caps, imap.AUTHPLAIN, imap.SASLIR)
	}

	return &Session{
		conn:                    conn,
		inputCollector:          inputCollector,
		connReader:              connReader,
		compressCh:              make(chan bool),
		scanner:                 scanner,
		backend:                 backend,
		caps:                    caps,
		sessionID:               sessionID,
		eventCh:                 eventCh,
		idleBulkTime:            idleBulkTime,
		version:                 version,
		cmdProfilerBuilder:      profiler,
		handleWG:                async.MakeWaitGroup(panicHandler),
		disableIMAPAuthenticate: disableIMAPAuthenticate,
		panicHandler:            panicHandler,
		log:                     logrus.WithField("pkg", "gluon/session").WithField("session", sessionID),
		featureFlagProvider:     featureFlagProvider,
		condStoreAvailable:      condStoreAvailable,
	}
}

func (s *Session) SetIncomingLogger(w io.Writer) {
	if w == nil {
		panic("setting a nil writer")
	}

	s.inLogger = w
}

func (s *Session) SetOutgoingLogger(w io.Writer) {
	if w == nil {
		panic("setting a nil writer")
	}

	s.outLogger = w
}

func (s *Session) SetTLSConfig(cfg *tls.Config) {
	if cfg == nil {
		panic("setting a nil TLS config")
	}

	s.tlsConfig = cfg

	s.addCapability(imap.StartTLS)
}

func (s *Session) Serve(ctx context.Context) error {
	defer s.done() //nolint: contextcheck
	defer s.handleWG.Wait()

	if err := s.greet(); err != nil {
		return err
	}

	profiler := s.cmdProfilerBuilder.New()
	defer s.cmdProfilerBuilder.Collect(profiler)

	return s.serve(profiling.WithProfiler(ctx, profiler))
}

func (s *Session) serve(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmdCh := s.startCommandReader(ctx)

	cmdWatcher := cmdwatcher.NewAndRun(
		ctx,
		s.sessionID,
		s.panicHandler,
		s.featureFlagProvider,
		func(msg string) error {
			return response.Ok().WithMessage(msg).Send(s)
		},
	)

	for {
		select {
		case update := <-s.state.GetStateUpdatesCh():
			if err := s.state.ApplyUpdate(ctx, update); err != nil {
				s.log.WithError(err).Error("Failed to apply state update")
			}

			if err := s.notifyFlush(ctx, false, func(res response.Response) error { return res.Send(s) }); err != nil {
				return err
			}

			continue

		case res, ok := <-cmdCh:
			if !ok {
				return nil
			}

			if res.err != nil {
				if err := response.Bad(res.command.Tag).WithError(res.err).Send(s); err != nil {
					return err
				}

				if s.errorCount += 1; s.errorCount >= maxSessionError {
					// there's no events like this in sentry so far.
					reporter.MessageWithContext(
						ctx,
						"Too many errors in session, closing connection",
						reporter.Context{"ID": s.imapID.String()},
					)

					return nil
				}

				continue
			} else {
				s.errorCount = 0
			}

			// The select above chooses randomly between a ready command and a ready update. Apply the updates that are
			// already queued so that the command sees everything that was committed before it was received.
			if s.state != nil {
				if err := s.state.ApplyQueuedUpdates(ctx); err != nil {
					s.log.WithError(err).Error("Failed to apply queued state updates")
				}
			}

			// Before proceeding with command execution, check whether we still have a valid state.
			// State can become invalid at any time, e.g.: deletion of a selected mailbox by another client.
			if s.state != nil && !s.state.IsValid() {
				return response.Bye().WithInconsistentState().Send(s)
			}

			switch cmd := res.command.Payload.(type) {
			case *command.Logout:
				return s.handleLogout(ctx, res.command.Tag, cmd)

			case *command.Compress:
				if err := s.handleCompress(ctx, res.command.Tag, cmd); err != nil {
					return err
				}

			case *command.Idle:
				if err := s.handleIdle(ctx, res.command.Tag, cmd, cmdCh); err != nil {
					if err := response.No(res.command.Tag).WithError(err).Send(s); err != nil {
						return fmt.Errorf("failed to send response to client: %w", err)
					}
				}

			default:
				respCh := s.handleOther(withStartTime(ctx, time.Now()), res.command.Tag, cmd, cmdWatcher.TrackedWithImapID(s.imapID))
				for res := range respCh {
					if err := res.Send(s); err != nil {
						go func() {
							defer async.HandlePanic(s.panicHandler)

							for range respCh {
								// Consume all invalid input on error that is still being produced by the ongoing
								// command.
							}
						}()

						return fmt.Errorf("failed to send response to client: %w", err)
					}
				}
			}

			if err := s.notifyCommandDone(ctx, res.command.Payload); err != nil {
				return err
			}

		case <-s.state.Done():
			return nil

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *Session) WriteResponse(res string) error {
	s.logOutgoing(res)

	if _, err := s.conn.Write([]byte(res + "\r\n")); err != nil {
		return err
	}

	return nil
}

func (s *Session) logIncoming(line []byte) {
	if s.inLogger == nil {
		return
	}

	writeLogBytes(s.inLogger, "C", strconv.Itoa(s.sessionID), line)
}

func (s *Session) logOutgoing(line string) {
	if s.outLogger == nil {
		return
	}

	writeLog(s.outLogger, "S", strconv.Itoa(s.sessionID), line)
}

func (s *Session) done() {
	// use the parent context(from session) if there is a need to access context specific values like reporter
	releaseContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	close(s.eventCh)

	if s.state != nil {
		if err := s.state.ReleaseState(releaseContext); err != nil {
			s.log.WithError(err).Error("Failed to close state")
		}
	}

	_ = s.conn.Close()
}

func (s *Session) addCapability(capability imap.Capability) {
	s.capsLock.Lock()
	defer s.capsLock.Unlock()

	if !slices.Contains(s.caps, capability) {
		s.caps = append(s.caps, capability)
	}
}

// nolint: unused
func (s *Session) remCapability(capability imap.Capability) {
	s.capsLock.Lock()
	defer s.capsLock.Unlock()

	if idx := slices.Index(s.caps, capability); idx >= 0 {
		s.caps = slices.Delete(s.caps, idx, idx+1)
	}
}

func (s *Session) tlsActive() bool {
	conn := s.conn
	if c, ok := conn.(*compressedConn); ok {
		conn = c.Conn
	}

	_, ok := conn.(*tls.Conn)
	return ok
}

// SetLoginRequiresTLS makes the session refuse LOGIN and AUTHENTICATE until the connection is encrypted, by IMAPS
// or STARTTLS. Until then it advertises LOGINDISABLED instead of its AUTH= mechanisms.
func (s *Session) SetLoginRequiresTLS() {
	s.loginRequiresTLS = true
}

// loginDisabled reports whether the session refuses to log in because the connection is not encrypted yet.
func (s *Session) loginDisabled() bool {
	return s.loginRequiresTLS && !s.tlsActive()
}

func (s *Session) advertised(caps []imap.Capability) []imap.Capability {
	if !s.tlsActive() {
		if !s.loginDisabled() {
			return caps
		}

		caps = slices.DeleteFunc(slices.Clone(caps), func(c imap.Capability) bool {
			return strings.HasPrefix(string(c), "AUTH=")
		})

		return append(caps, imap.LoginDisabled)
	}

	return slices.DeleteFunc(slices.Clone(caps), func(c imap.Capability) bool { return c == imap.StartTLS })
}

// greet sends the greeting. It advertises what CAPABILITY would before login: a client may take the greeting's list
// as the current capabilities and skip asking.
func (s *Session) greet() error {
	s.capsLock.Lock()
	defer s.capsLock.Unlock()

	caps := slices.DeleteFunc(slices.Clone(s.caps), func(c imap.Capability) bool {
		return !imap.IsCapabilityAvailableBeforeAuth(c)
	})

	return response.Ok().
		WithItems(response.ItemCapability(s.advertised(caps)...)).
		WithMessage(fmt.Sprintf("%v %v - gluon session ID %v", s.version.Name, s.version.Version.String(), s.sessionID)).
		Send(s)
}

func (s *Session) decodeMailboxName(name string) (string, error) {
	delimiter := s.backend.GetDelimiter()

	split := strings.SplitAfterN(name, delimiter, 2)
	if !strings.EqualFold(split[0], fmt.Sprintf("INBOX%v", delimiter)) || len(split) != 2 {
		return s.mailboxNameToUTF8(name)
	}

	return s.mailboxNameToUTF8(fmt.Sprintf("INBOX%v%v", delimiter, split[1]))
}

func (s *Session) CloseWithBye(reason string) error {
	var retErr error
	s.closeOnce.Do(func() {
		if reason == "" {
			reason = "Connection closed by server"
		}

		_ = response.Bye().WithMessage(reason).Send(s)
		if err := s.conn.Close(); err != nil {
			retErr = err
		}
	})
	return retErr
}
