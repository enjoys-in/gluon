Commands we lack: ENABLE, SETACL, GETACL, DELETEACL, LISTRIGHTS, MYRIGHTS, GETMETADATA, SETMETADATA, UNAUTHENTICATE, UIDBATCHES, GETJMAPACCESS.

Capabilities we lack, and why:

Capability	What's missing in Gluon
LITERAL+	The parser only accepts {n}, never {n+}.
CHILDREN	Nothing emits \HasChildren or \HasNoChildren.
SPECIAL-USE, CREATE-SPECIAL-USE	Attributes exist in imap/attributes.go. There is no capability token and no CREATE … USE (…).
LIST-EXTENDED, LIST-STATUS, LIST-METADATA	LIST takes only a reference and a pattern, with no selection or return options.
ESEARCH, SEARCHRES, ESORT, SORT=DISPLAY	SEARCH has no RETURN (…).
WITHIN	No OLDER or YOUNGER search keys.
CONDSTORE, QRESYNC	No MODSEQ in FETCH, SEARCH, STORE or SELECT.
OBJECTID+, PREVIEW, STATUS=SIZE	STATUS supports only messages, recent, uidnext, uidvalidity and unseen. There are no EMAILID, THREADID, MAILBOXID or PREVIEW attributes.
MULTIAPPEND	APPEND parses one message.
BINARY	No BINARY fetch attribute.
UTF8=ACCEPT, IMAP4rev2	Not implemented.
SASL-IR, AUTH=OAUTHBEARER, AUTH=XOAUTH2	Only PLAIN is supported, and the server always waits for a continuation.
LOGINDISABLED	Same as #2 above.
ACL, RIGHTS=	No ACL commands.
METADATA, METADATA-SERVER	No metadata commands.
QUOTA=RES-STORAGE, QUOTA=SET	We have only GETQUOTA and GETQUOTAROOT.
UIDONLY, UIDBATCHES	Not implemented.
MESSAGELIMIT=, SAVELIMIT=	Not implemented.
UNAUTHENTICATE	Not implemented.
For BINARY, MULTIAPPEND, UTF8, PREVIEW and CREATE-USE I inferred "missing" from nothing in the parsers matching. I did not read  's handlers line by line.

We already match   on IDLE, MOVE, UIDPLUS, UNSELECT, ID, SORT, THREAD=REFERENCES, QUOTA, NAMESPACE and STARTTLS.

Most likely to matter for real clients: LITERAL+, CHILDREN, SPECIAL-USE, LOGINDISABLED, ENABLE, ESEARCH, LIST-EXTENDED/LIST-STATUS, CONDSTORE/QRESYNC, MULTIAPPEND and SASL-IR. ACL, METADATA, UIDONLY, UIDBATCHES and JMAPACCESS are niche.