package session

import (
	"bufio"
	"crypto/tls"

	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
)

func (s *Session) handleStartTLS(tag string, _ *command.StartTLS) error {
	if s.tlsConfig == nil {
		return response.No(tag).WithError(ErrTLSUnavailable).Send(s)
	}

	if s.tlsActive() {
		return response.No(tag).WithError(ErrTLSActive).Send(s)
	}

	if err := response.Ok(tag).WithMessage("Begin TLS negotiation now").Send(s); err != nil {
		return err
	}

	conn := tls.Server(s.conn, s.tlsConfig)

	if err := conn.Handshake(); err != nil {
		return err
	}

	s.conn = conn

	s.connReader = bufio.NewReader(s.conn)

	s.inputCollector.Reset()
	s.inputCollector.SetSource(s.connReader)

	return nil
}
