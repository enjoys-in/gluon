package state

import (
	"bytes"
	"io"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/internal/ids"
	"github.com/ProtonMail/gluon/rfc822"
)

func (state *State) literalToStore(literal []byte, internalID imap.InternalMessageID) (io.Reader, int, error) {
	if !state.user.KeepsGluonIDHeader() {
		return bytes.NewReader(literal), len(literal), nil
	}

	return rfc822.SetHeaderValueNoMemCopy(literal, ids.InternalIDKey, internalID.String())
}

func (state *State) literalBytesToStore(literal []byte, internalID imap.InternalMessageID) ([]byte, error) {
	if !state.user.KeepsGluonIDHeader() {
		return literal, nil
	}

	return rfc822.SetHeaderValue(literal, ids.InternalIDKey, internalID.String())
}
