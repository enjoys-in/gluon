package response

import (
	"github.com/ProtonMail/gluon/imap"
)

// imap4rev2Session is a session whose client has enabled IMAP4rev2 (RFC 9051). It is then sent no RECENT response
// and no \Recent flag, which RFC 9051 removed.
type imap4rev2Session interface {
	IMAP4rev2() bool
}

func isIMAP4rev2(s Session) bool {
	session, ok := s.(imap4rev2Session)

	return ok && session.IMAP4rev2()
}

func withoutRecentFlag(r *fetch) *fetch {
	for i, item := range r.items {
		if flags, ok := item.(*itemFlags); ok && flags.flags.ContainsUnchecked(imap.FlagRecentLowerCase) {
			items := append([]Item(nil), r.items...)
			items[i] = ItemFlags(flags.flags.Remove(imap.FlagRecent))

			return &fetch{seq: r.seq, uid: r.uid, items: items}
		}
	}

	return r
}
