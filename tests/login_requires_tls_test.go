package tests

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

type loginRequiresTLSOption struct{}

func (loginRequiresTLSOption) apply(options *serverOptions) {
	options.loginRequiresTLS = true
}

// withLoginRequiresTLS refuses LOGIN and AUTHENTICATE until the connection is encrypted.
func withLoginRequiresTLS() serverOption {
	return loginRequiresTLSOption{}
}

// greeting dials the server and returns a connection that has not read the greeting yet.
func greeting(tb testing.TB, s *testSession) *testConnection {
	conn, err := net.Dial(s.listener.Addr().Network(), s.listener.Addr().String())
	require.NoError(tb, err)

	return newTestConnection(tb, conn)
}

func TestGreetingAdvertisesPreAuthCapabilities(t *testing.T) {
	runServer(t, defaultServerOptions(t), func(s *testSession) {
		c := greeting(t, s)
		defer func() { require.NoError(t, c.disconnect()) }()

		c.Sx(`^\* OK \[CAPABILITY AUTH=PLAIN ID IDLE IMAP4rev1 IMAP4rev2 LITERAL\+ SASL-IR STARTTLS\] .*\r\n`)
	})
}

func TestLoginRequiresTLSGreeting(t *testing.T) {
	runServer(t, defaultServerOptions(t, withLoginRequiresTLS()), func(s *testSession) {
		c := greeting(t, s)
		defer func() { require.NoError(t, c.disconnect()) }()

		c.Sx(`^\* OK \[CAPABILITY ID IDLE IMAP4rev1 IMAP4rev2 LITERAL\+ LOGINDISABLED SASL-IR STARTTLS\] .*\r\n`)
	})
}

func TestLoginRequiresTLS(t *testing.T) {
	runOneToOneTest(t, defaultServerOptions(t, withLoginRequiresTLS()), func(c *testConnection, _ *testSession) {
		c.C("A001 capability")
		c.S(`* CAPABILITY ID IDLE IMAP4rev1 IMAP4rev2 LITERAL+ LOGINDISABLED SASL-IR STARTTLS`)
		c.OK("A001")

		c.C("A002 login user pass")
		c.S("A002 NO [PRIVACYREQUIRED] log in over TLS: use STARTTLS or IMAPS")

		c.C("A003 AUTHENTICATE PLAIN")
		c.S("+")
		c.C(base64AuthString("user", "pass"))
		c.S("A003 NO [PRIVACYREQUIRED] log in over TLS: use STARTTLS or IMAPS")

		c.C("A004 starttls")
		c.S("A004 OK Begin TLS negotiation now")

		c.upgradeConnection()

		c.C("A005 capability")
		c.S(`* CAPABILITY AUTH=PLAIN ID IDLE IMAP4rev1 IMAP4rev2 LITERAL+ SASL-IR`)
		c.OK("A005")

		c.C("A006 login user pass")
		c.S(`A006 OK [CAPABILITY ACL AUTH=PLAIN BINARY CHILDREN CONDSTORE CREATE-SPECIAL-USE ENABLE ESEARCH ESORT ID IDLE IMAP4rev1 IMAP4rev2 LIST-EXTENDED LIST-STATUS LITERAL+ METADATA MOVE MULTIAPPEND NAMESPACE NOTIFY OBJECTID PREVIEW QRESYNC QUOTA QUOTA=RES-STORAGE QUOTASET RIGHTS=texk SASL-IR SEARCHRES SORT SORT=DISPLAY SPECIAL-USE STATUS=SIZE THREAD=ORDEREDSUBJECT THREAD=REFERENCES UIDBATCHES UIDONLY UIDPLUS UNAUTHENTICATE UNSELECT UTF8=ACCEPT WITHIN] Logged in`)
	})
}
