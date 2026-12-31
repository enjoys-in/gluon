package tests

import (
	"fmt"
	"testing"
	"time"

	"github.com/ProtonMail/gluon/internal/ids"
	"github.com/emersion/go-imap/client"
	"github.com/stretchr/testify/require"
)

type gluonIDHeaderOption struct{}

func (gluonIDHeaderOption) apply(options *serverOptions) {
	options.gluonIDHeader = true
}

// withGluonIDHeader stores messages with the X-Pm-Gluon-Id header, as upstream Gluon does.
func withGluonIDHeader() serverOption {
	return gluonIDHeaderOption{}
}

func TestGluonIDHeader_NotServedByDefault(t *testing.T) {
	literal := buildRFC5322TestLiteral("To: foo@bar.com\r\n")

	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		mboxID := s.mailboxCreated("user", []string{"saved"})
		s.messageCreated("user", mboxID, []byte(literal), time.Now())
		s.flush("user")

		c.C("A001 APPEND saved {" + fmt.Sprint(len(literal)) + "}")
		c.S("+ Ready")
		c.C(literal).OK("A001")

		c.C("A002 SELECT saved").OK("A002")

		for _, seq := range []int{1, 2} {
			c.C(fmt.Sprintf("A003 FETCH %d (RFC822.SIZE BODY.PEEK[])", seq))
			c.S(fmt.Sprintf("* %d FETCH (RFC822.SIZE %d BODY[] {%d}\r\n%s)", seq, len(literal), len(literal), literal))
			c.OK("A003")
		}
	})
}

func TestGluonIDHeader_ServedWithOption(t *testing.T) {
	runOneToOneTestClientWithAuth(t, defaultServerOptions(t, withGluonIDHeader()), func(client *client.Client, s *testSession) {
		mboxID := s.mailboxCreated("user", []string{"saved"})
		s.messageCreated("user", mboxID, []byte(buildRFC5322TestLiteral("To: foo@bar.com\r\n")), time.Now())
		s.flush("user")

		_, err := client.Select("saved", false)
		require.NoError(t, err)

		require.Contains(t, fetchMessageBody(t, client, 1), ids.InternalIDKey+": ")
	})
}
