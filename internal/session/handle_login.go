package session

import (
	"context"

	"github.com/ProtonMail/gluon/events"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/internal/state"
	"github.com/ProtonMail/gluon/profiling"
)

func (s *Session) handleLogin(ctx context.Context, tag string, cmd *command.Login, ch chan response.Response) error {
	profiling.Start(ctx, profiling.CmdTypeLogin)
	defer profiling.Stop(ctx, profiling.CmdTypeLogin)

	return s.login(tag, cmd.UserID, ch, func() (*state.State, error) {
		return s.backend.GetState(ctx, cmd.UserID, []byte(cmd.Password), s.sessionID)
	})
}

// login logs the session in with the state getState returns for the user.
func (s *Session) login(tag, username string, ch chan response.Response, getState func() (*state.State, error)) error {
	s.userLock.Lock()
	defer s.userLock.Unlock()

	s.capsLock.Lock()
	defer s.capsLock.Unlock()

	// If already authenticated, return BAD (it seems that NO is reserved for login failures).
	// This matches the behaviour of dovecot and gmail.
	if s.state != nil {
		return response.Bad(tag).WithError(ErrAlreadyAuthenticated)
	}

	if s.loginDisabled() {
		return response.No(tag).WithItems(response.ItemPrivacyRequired()).WithError(ErrLoginRequiresTLS)
	}

	state, err := getState()
	if err != nil {
		s.eventCh <- events.LoginFailed{
			SessionID: s.sessionID,
			Username:  username,
		}

		return err
	}

	s.state = state

	if s.aclEnforcement {
		state.EnableACLEnforcement()
	}

	ch <- response.Ok(tag).WithItems(response.ItemCapability(s.advertised(s.caps)...)).WithMessage("Logged in")

	s.eventCh <- events.Login{
		SessionID: s.sessionID,
		UserID:    state.UserID(),
	}

	// We set the IMAP ID extension value after login, since it's possible that the client may have sent it before.
	// This ensures that the ID is correctly set for the connection.
	state.SetConnMetadataKeyValue(imap.IMAPIDConnMetadataKey, s.imapID)

	return nil
}
