package tests

import (
	"testing"

	"github.com/ProtonMail/gluon/connector"
	"github.com/ProtonMail/gluon/imap"
)

type namespacesOption struct {
	namespaces imap.Namespaces
}

func (opt namespacesOption) apply(options *serverOptions) {
	options.namespaces = &opt.namespaces
}

func withNamespaces(namespaces imap.Namespaces) serverOption {
	return namespacesOption{namespaces: namespaces}
}

func dummyConnector(s *testSession, user string) *connector.Dummy {
	return s.conns[s.userIDs[user]].(*connector.Dummy)
}

func TestNamespaceOptionShared(t *testing.T) {
	options := defaultServerOptions(t, withNamespaces(imap.Namespaces{Shared: []imap.Namespace{{Prefix: "Shared/"}}}))

	runOneToOneTestWithAuth(t, options, func(c *testConnection, _ *testSession) {
		c.C("A001 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) NIL (("Shared/" "/"))`)
		c.S("A001 OK NAMESPACE")
	})
}

func TestNamespaceOptionEveryKind(t *testing.T) {
	options := defaultServerOptions(t, withNamespaces(imap.Namespaces{
		Personal:   []imap.Namespace{{Prefix: ""}},
		OtherUsers: []imap.Namespace{{Prefix: "Other Users/"}},
		Shared:     []imap.Namespace{{Prefix: "Public/"}, {Prefix: "Team/", Delimiter: "/"}},
	}))

	runOneToOneTestWithAuth(t, options, func(c *testConnection, _ *testSession) {
		c.C("A001 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) (("Other Users/" "/")) (("Public/" "/")("Team/" "/"))`)
		c.S("A001 OK NAMESPACE")
	})
}

func TestNamespaceOptionWithoutPersonal(t *testing.T) {
	options := defaultServerOptions(t, withNamespaces(imap.Namespaces{
		Personal: []imap.Namespace{},
		Shared:   []imap.Namespace{{Prefix: "Shared/"}},
	}))

	runOneToOneTestWithAuth(t, options, func(c *testConnection, _ *testSession) {
		c.C("A001 NAMESPACE")
		c.S(`* NAMESPACE NIL NIL (("Shared/" "/"))`)
		c.S("A001 OK NAMESPACE")
	})
}

func TestNamespaceOptionCustomDelimiter(t *testing.T) {
	options := defaultServerOptions(t, withDelimiter("."), withNamespaces(imap.Namespaces{Shared: []imap.Namespace{{Prefix: "Shared."}}}))

	runOneToOneTestWithAuth(t, options, func(c *testConnection, _ *testSession) {
		c.C("A001 NAMESPACE")
		c.S(`* NAMESPACE (("" ".")) NIL (("Shared." "."))`)
		c.S("A001 OK NAMESPACE")
	})
}

func TestNamespaceOptionPrefixIsQuoted(t *testing.T) {
	options := defaultServerOptions(t, withNamespaces(imap.Namespaces{Shared: []imap.Namespace{{Prefix: `Team "A" \ B/`}}}))

	runOneToOneTestWithAuth(t, options, func(c *testConnection, _ *testSession) {
		c.C("A001 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) NIL (("Team \"A\" \\ B/" "/"))`)
		c.S("A001 OK NAMESPACE")
	})
}

func TestNamespaceConnectorReplacesOption(t *testing.T) {
	options := defaultServerOptions(t, withNamespaces(imap.Namespaces{Shared: []imap.Namespace{{Prefix: "Shared/"}}}))

	runOneToOneTestWithAuth(t, options, func(c *testConnection, s *testSession) {
		// A nil list keeps the server's namespaces.
		dummyConnector(s, "user").SetNamespaces(imap.Namespaces{OtherUsers: []imap.Namespace{{Prefix: "Users/"}}})

		c.C("A001 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) (("Users/" "/")) (("Shared/" "/"))`)
		c.S("A001 OK NAMESPACE")

		dummyConnector(s, "user").SetNamespaces(imap.Namespaces{Shared: []imap.Namespace{{Prefix: "Gemeinsam/"}}})

		c.C("A002 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) NIL (("Gemeinsam/" "/"))`)
		c.S("A002 OK NAMESPACE")

		// A user without shares gets NIL.
		dummyConnector(s, "user").SetNamespaces(imap.Namespaces{Shared: []imap.Namespace{}})

		c.C("A003 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) NIL NIL`)
		c.S("A003 OK NAMESPACE")
	})
}

func TestNamespaceConnectorPerUser(t *testing.T) {
	options := defaultServerOptions(t, withCredentials([]credentials{
		{usernames: []string{"user1"}, password: "pass"},
		{usernames: []string{"user2"}, password: "pass"},
	}))

	runTest(t, options, []int{1, 2}, func(c map[int]*testConnection, s *testSession) {
		dummyConnector(s, "user1").SetNamespaces(imap.Namespaces{Shared: []imap.Namespace{{Prefix: "Shared/"}}})

		c[1].Login("user1", "pass")
		c[2].Login("user2", "pass")

		c[1].C("A001 NAMESPACE")
		c[1].S(`* NAMESPACE (("" "/")) NIL (("Shared/" "/"))`)
		c[1].S("A001 OK NAMESPACE")

		c[2].C("B001 NAMESPACE")
		c[2].S(`* NAMESPACE (("" "/")) NIL NIL`)
		c[2].S("B001 OK NAMESPACE")
	})
}

func TestNamespacePrefixEncoding(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		dummyConnector(s, "user").SetNamespaces(imap.Namespaces{Shared: []imap.Namespace{{Prefix: "Geteilt-ä/"}}})

		c.C("A001 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) NIL (("Geteilt-&AOQ-/" "/"))`)
		c.S("A001 OK NAMESPACE")

		c.C("A002 ENABLE UTF8=ACCEPT").S("* ENABLED UTF8=ACCEPT").OK("A002")

		c.C("A003 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) NIL (("Geteilt-ä/" "/"))`)
		c.S("A003 OK NAMESPACE")
	})
}

// The connector creates the shared mailboxes under the prefix it gives, as any other mailbox.
func TestNamespaceSharedMailboxes(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, s *testSession) {
		dummyConnector(s, "user").SetNamespaces(imap.Namespaces{Shared: []imap.Namespace{{Prefix: "Shared/"}}})

		s.mailboxCreated("user", []string{"Shared"})
		s.mailboxCreated("user", []string{"Shared", "Support"})
		tickets := s.mailboxCreated("user", []string{"Shared", "Support", "Tickets"})
		s.messageCreatedFromFile("user", tickets, "testdata/afternoon-meeting.eml")

		c.C("A001 NAMESPACE")
		c.S(`* NAMESPACE (("" "/")) NIL (("Shared/" "/"))`)
		c.S("A001 OK NAMESPACE")

		c.C(`A002 LIST "Shared/" "*"`)
		c.S(
			`* LIST (\HasChildren \Unmarked) "/" "Shared/Support"`,
			`* LIST (\HasNoChildren \Marked) "/" "Shared/Support/Tickets"`,
		)
		c.OK("A002")

		c.C(`A003 LIST "" "Shared/%"`)
		c.S(`* LIST (\HasChildren \Unmarked) "/" "Shared/Support"`)
		c.OK("A003")

		c.C(`A004 LIST "" "%"`)
		c.S(
			`* LIST (\HasNoChildren \Unmarked) "/" "INBOX"`,
			`* LIST (\HasChildren \Unmarked) "/" "Shared"`,
		)
		c.OK("A004")

		c.C(`A005 LIST "" "Shared/*" RETURN (CHILDREN STATUS (MESSAGES))`)
		c.S(
			`* LIST (\HasChildren \Unmarked) "/" "Shared/Support"`,
			`* STATUS "Shared/Support" (MESSAGES 0)`,
			`* LIST (\HasNoChildren \Marked) "/" "Shared/Support/Tickets"`,
			`* STATUS "Shared/Support/Tickets" (MESSAGES 1)`,
		)
		c.OK("A005")

		c.C(`A006 LSUB "" "Shared/*"`)
		c.S(
			`* LSUB (\Unmarked) "/" "Shared/Support"`,
			`* LSUB (\Marked) "/" "Shared/Support/Tickets"`,
		)
		c.OK("A006")

		c.C(`A007 LIST (SUBSCRIBED) "" "Shared/Support/%"`)
		c.S(`* LIST (\HasNoChildren \Marked \Subscribed) "/" "Shared/Support/Tickets"`)
		c.OK("A007")

		c.C(`A008 STATUS "Shared/Support/Tickets" (MESSAGES)`)
		c.S(`* STATUS "Shared/Support/Tickets" (MESSAGES 1)`)
		c.OK("A008")

		c.C(`A009 SELECT "Shared/Support/Tickets"`).Sxe(`\* 1 EXISTS`).OK("A009")

		c.C(`A010 CREATE "Shared/Support/Tickets/Done"`).OK("A010")
		c.C(`A011 LIST "" "Shared/Support/Tickets*"`)
		c.S(
			`* LIST (\HasChildren \Unmarked) "/" "Shared/Support/Tickets"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "Shared/Support/Tickets/Done"`,
		)
		c.OK("A011")
	})
}

// Nested folders: CREATE makes the missing parents, DELETE of a parent keeps its children, the parent turning into a
// \Noselect level (RFC 3501 section 6.3.4), and RENAME moves the children along.
func TestNamespaceNestedFolders(t *testing.T) {
	runOneToOneTestWithAuth(t, defaultServerOptions(t), func(c *testConnection, _ *testSession) {
		c.C(`A001 CREATE Projects/Alpha/Notes`).OK("A001")

		c.C(`A002 LIST "" "Projects*"`)
		c.S(
			`* LIST (\HasChildren \Unmarked) "/" "Projects"`,
			`* LIST (\HasChildren \Unmarked) "/" "Projects/Alpha"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "Projects/Alpha/Notes"`,
		)
		c.OK("A002")

		c.C(`A003 CREATE Projects/Beta`).OK("A003")
		c.C(`A004 LIST "" "Projects/%"`)
		c.S(
			`* LIST (\HasChildren \Unmarked) "/" "Projects/Alpha"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "Projects/Beta"`,
		)
		c.OK("A004")

		c.C(`A005 DELETE Projects/Alpha`).OK("A005")
		c.C(`A006 LIST "" "Projects/*"`)
		c.S(
			`* LIST (\HasChildren \Noselect) "/" "Projects/Alpha"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "Projects/Alpha/Notes"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "Projects/Beta"`,
		)
		c.OK("A006")
		c.C(`A007 SELECT Projects/Alpha`).NO("A007")

		c.C(`A008 RENAME Projects Archive`).OK("A008")
		c.C(`A009 LIST "" "*"`)
		c.S(
			`* LIST (\HasNoChildren \Unmarked) "/" "INBOX"`,
			`* LIST (\HasChildren \Unmarked) "/" "Archive"`,
			`* LIST (\HasChildren \Noselect) "/" "Archive/Alpha"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "Archive/Alpha/Notes"`,
			`* LIST (\HasNoChildren \Unmarked) "/" "Archive/Beta"`,
		)
		c.OK("A009")

		c.C(`A010 SELECT Projects/Beta`).NO("A010")
		c.C(`A011 SELECT Archive/Alpha/Notes`).OK("A011")
	})
}
