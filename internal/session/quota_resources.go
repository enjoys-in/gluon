package session

import (
	"strings"

	"github.com/ProtonMail/gluon/imap"
)

// SetQuotaResources advertises QUOTA=RES-<name> for each quota resource the connector reports (RFC 9208).
func (s *Session) SetQuotaResources(names []string) {
	for _, name := range names {
		s.addCapability(imap.Capability("QUOTA=RES-" + strings.ToUpper(name)))
	}
}
