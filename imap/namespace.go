package imap

// Namespace is a prefix that names of mailboxes start with, and the hierarchy delimiter of the names under it
// (RFC 2342). An empty delimiter stands for the server's one.
type Namespace struct {
	Prefix    string
	Delimiter string
}

// Namespaces are the namespaces of the three kinds a NAMESPACE response lists: the user's own mailboxes, mailboxes
// of other users and shared mailboxes. A nil list keeps the namespaces the server gives that kind, a list that is
// empty but not nil is answered as NIL.
type Namespaces struct {
	Personal   []Namespace
	OtherUsers []Namespace
	Shared     []Namespace
}
