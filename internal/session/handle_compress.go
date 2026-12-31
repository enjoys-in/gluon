package session

import (
	"bufio"
	"compress/flate"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
)

var (
	ErrUnknownCommand     = errors.New("unknown command")
	ErrCompressionActive  = errors.New("compression is already active")
	ErrUnknownCompression = errors.New("unknown compression mechanism, only DEFLATE is supported")
)

// compressedConn is a connection compressed with DEFLATE in both directions (RFC 4978). Every write is flushed so the
// client gets each response right away.
type compressedConn struct {
	net.Conn

	r io.Reader

	w  *flate.Writer
	wl sync.Mutex
}

func (c *compressedConn) Read(b []byte) (int, error) {
	return c.r.Read(b)
}

func (c *compressedConn) Write(b []byte) (int, error) {
	c.wl.Lock()
	defer c.wl.Unlock()

	n, err := c.w.Write(b)
	if err != nil {
		return n, err
	}

	return n, c.w.Flush()
}

// EnableCompress offers COMPRESS=DEFLATE (RFC 4978).
func (s *Session) EnableCompress() {
	s.compressOffered = true

	s.addCapability(imap.CompressDeflate)
}

// handleCompress runs on the serve loop. It tells the command reader whether to read compressed input from now on;
// the client sends nothing until it has seen the result.
func (s *Session) handleCompress(ctx context.Context, tag string, cmd *command.Compress) error {
	on, err := s.compress(tag, cmd)

	select {
	case s.compressCh <- on:
	case <-ctx.Done():
	}

	return err
}

func (s *Session) compress(tag string, cmd *command.Compress) (bool, error) {
	switch {
	case !s.compressOffered:
		return false, response.Bad(tag).WithError(ErrUnknownCommand).Send(s)

	case s.state == nil:
		return false, response.Bad(tag).WithError(ErrNotAuthenticated).Send(s)

	case s.compressed():
		return false, response.Bad(tag).WithError(ErrCompressionActive).Send(s)

	case !strings.EqualFold(cmd.Mechanism, "DEFLATE"):
		return false, response.Bad(tag).WithError(ErrUnknownCompression).Send(s)
	}

	if err := response.Ok(tag).WithMessage("DEFLATE active").Send(s); err != nil {
		return false, err
	}

	w, err := flate.NewWriter(s.conn, flate.BestSpeed)
	if err != nil {
		return false, err
	}

	s.conn = &compressedConn{Conn: s.conn, r: flate.NewReader(s.connReader), w: w}

	return true, nil
}

func (s *Session) compressed() bool {
	_, ok := s.conn.(*compressedConn)
	return ok
}

// waitCompress is called by the command reader after a COMPRESS command: it switches the input to the compressed
// stream if the serve loop turned compression on.
func (s *Session) waitCompress(ctx context.Context) bool {
	select {
	case on := <-s.compressCh:
		if on {
			s.inputCollector.Reset()
			s.inputCollector.SetSource(bufio.NewReader(s.conn))
		}

		return true

	case <-ctx.Done():
		return false
	}
}
