package session

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/emersion/go-imap/utf7"
)

var (
	ErrInvalidUTF8MailboxName = errors.New("invalid UTF-8 mailbox name")
	ErrCharsetWithUTF8        = errors.New("a charset cannot be given once UTF8=ACCEPT is enabled")
)

// handleEnable enables the capabilities that have to be asked for (RFC 5161): IMAP4rev2, UTF8=ACCEPT, UIDONLY, CONDSTORE and QRESYNC. As the RFC
// asks, other names are ignored and the response lists what this command enabled.
func (s *Session) handleEnable(ctx context.Context, tag string, cmd *command.Enable, ch chan response.Response) error {
	var enabled []imap.Capability

	for _, capability := range cmd.Capabilities {
		switch {
		case strings.EqualFold(capability, string(imap.UTF8Accept)) && !s.utf8Enabled:
			s.utf8Enabled = true

			enabled = append(enabled, imap.UTF8Accept)

		case strings.EqualFold(capability, string(imap.UIDOnly)) && !s.uidOnly.Load():
			s.uidOnly.Store(true)

			enabled = append(enabled, imap.UIDOnly)

		case strings.EqualFold(capability, string(imap.IMAP4rev2)) && !s.imap4rev2.Load():
			s.state.EnableIMAP4rev2()
			s.imap4rev2.Store(true)

			enabled = append(enabled, imap.IMAP4rev2)
		}
	}

	// condStoreNew is true if CONDSTORE was enabled by this command, no matter by which capability.
	var condStoreNew bool

	// QRESYNC implies CONDSTORE. Both are reported if the client asked for both, no matter in which order, so that
	// ENABLE QRESYNC CONDSTORE and ENABLE CONDSTORE QRESYNC lead to the same state (RFC 7162 section 3.2.3).
	requested := make(map[imap.Capability]struct{}, len(cmd.Capabilities))

	for _, name := range cmd.Capabilities {
		requested[imap.Capability(strings.ToUpper(name))] = struct{}{}
	}

	if _, ok := requested[imap.QRESYNC]; ok && s.condStoreAvailable {
		if s.state.EnableCondStore() {
			condStoreNew = true
		}

		if s.state.EnableQResync() {
			enabled = append(enabled, imap.QRESYNC)
		}
	}

	if _, ok := requested[imap.CONDSTORE]; ok && s.condStoreAvailable {
		if s.state.EnableCondStore() {
			condStoreNew = true
		}

		if condStoreNew {
			enabled = append(enabled, imap.CONDSTORE)
		}
	}

	if condStoreNew {
		if err := sendSelectedHighestModSeq(ctx, s, ch, true); err != nil {
			return err
		}
	}

	ch <- response.Enabled(enabled...)

	ch <- response.Ok(tag).WithMessage("ENABLE")

	return nil
}

// mailboxNameToUTF8 converts a mailbox name from how the client writes it: from modified UTF-7, or from UTF-8 once
// the client has enabled UTF8=ACCEPT (RFC 6855) or IMAP4rev2 (RFC 9051).
func (s *Session) mailboxNameToUTF8(name string) (string, error) {
	if !s.utf8MailboxNames() {
		return utf7.Encoding.NewDecoder().String(name)
	}

	if !utf8.ValidString(name) {
		return "", ErrInvalidUTF8MailboxName
	}

	// RFC 6855 does not allow control characters, line separators and paragraph separators in a mailbox name.
	for _, r := range name {
		if r <= 0x1f || (r >= 0x7f && r <= 0x9f) || r == 0x2028 || r == 0x2029 {
			return "", ErrInvalidUTF8MailboxName
		}
	}

	return name, nil
}

// mailboxNameFromUTF8 converts a mailbox name to how the client reads it: modified UTF-7, or UTF-8 once the client
// has enabled UTF8=ACCEPT or IMAP4rev2.
func (s *Session) mailboxNameFromUTF8(name string) (string, error) {
	if s.utf8MailboxNames() {
		return name, nil
	}

	return utf7.Encoding.NewEncoder().String(name)
}
