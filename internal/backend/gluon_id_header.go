package backend

import (
	"bytes"
	"io"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/ids"
	"github.com/ProtonMail/gluon/rfc822"
)

// KeepGluonIDHeader makes users loaded from now on store messages with the X-Pm-Gluon-Id header.
func (b *Backend) KeepGluonIDHeader() {
	b.gluonIDHeader = true
}

func (user *user) literalToStore(literal []byte, internalID imap.InternalMessageID) (io.Reader, int, error) {
	if !user.gluonIDHeader {
		return bytes.NewReader(literal), len(literal), nil
	}

	return rfc822.SetHeaderValueNoMemCopy(literal, ids.InternalIDKey, internalID.String())
}
