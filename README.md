<p align="center">
<h1 align="center">Gluon</h1>
<p align="center">An <a href="https://datatracker.ietf.org/doc/html/rfc3501">IMAP4rev1</a> library focusing on correctness, stability and performance.</p>
<p align="center">
<a href="https://github.com/ProtonMail/gluon/actions/workflows/release.yml"><img src="https://github.com/ProtonMail/gluon/actions/workflows/release.yml/badge.svg?branch=master" alt="CI Status"></a>
<a href="https://pkg.go.dev/github.com/ProtonMail/gluon"><img src="https://pkg.go.dev/badge/github.com/ProtonMail/gluon" alt="GoDoc"></a>
<a href="https://goreportcard.com/report/github.com/ProtonMail/gluon"><img src="https://goreportcard.com/badge/github.com/ProtonMail/gluon" alt="Go Report Card"></a>
<a href="LICENSE"><img src="https://img.shields.io/github/license/ProtonMail/gluon.svg" alt="License"></a>
</p>

# This fork (enjoys-in/gluon)

A fork of [ProtonMail/gluon](https://github.com/ProtonMail/gluon) for running Gluon as a general IMAP server behind
your own backend (the "connector"). It tracks upstream `dev` and adds the following. Every behaviour that is not part of
standard IMAP is opt-in.

## Capabilities

Always advertised (after login unless noted):

| Area | Capabilities |
|---|---|
| Base | `IMAP4rev1` `IMAP4rev2` `IDLE` `UNSELECT` `UIDPLUS` `MOVE` `ID` `NAMESPACE` `ENABLE` |
| Login | `AUTH=PLAIN` `SASL-IR` `LITERAL+` `STARTTLS` (before login), `UNAUTHENTICATE` |
| Mailboxes | `CHILDREN` `SPECIAL-USE` `CREATE-SPECIAL-USE` `LIST-EXTENDED` `LIST-STATUS` `STATUS=SIZE` `OBJECTID` |
| Search and sort | `ESEARCH` `SEARCHRES` `WITHIN` `SORT` `ESORT` `SORT=DISPLAY` `THREAD=REFERENCES` `THREAD=ORDEREDSUBJECT` |
| Messages | `MULTIAPPEND` `BINARY` `PREVIEW` `UTF8=ACCEPT` `UIDONLY` `UIDBATCHES` |
| Sync | `CONDSTORE` `QRESYNC` (RFC 7162), `NOTIFY` (RFC 5465) |
| Quota | `QUOTA` `QUOTASET` `QUOTA=RES-STORAGE` (the resources are set with `WithQuotaResources`) |
| Rights and metadata | `ACL` `RIGHTS=texk` `METADATA` |

Advertised only with a server option:

| Option | Adds |
|---|---|
| `WithOAuthLogin()` | `AUTH=OAUTHBEARER` `AUTH=XOAUTH2` (the connector checks the token with `AuthorizeToken`) |
| `WithLoginRequiresTLS()` | `LOGINDISABLED` until STARTTLS, and refuses LOGIN/AUTHENTICATE in clear text |
| `WithMessageLimit(n)` | `MESSAGELIMIT=n` (RFC 9738): a command processes at most n messages |
| `WithGmailExtension()` | `X-GM-EXT-1`: `X-GM-LABELS` in FETCH, STORE, SEARCH, SORT and THREAD; `X-GM-MSGID` and `X-GM-THRID` in FETCH, SEARCH, SORT and THREAD. `X-GM-RAW` is answered `BAD`. |
| `WithXList()` | `XLIST`: Gmail's older LIST, with `\Inbox` on INBOX and `\AllMail`, `\Spam`, `\Starred` for `\All`, `\Junk`, `\Flagged` |
| `WithCompress()` | `COMPRESS=DEFLATE` (RFC 4978): after login the connection is compressed both ways, over TLS too |

`NOTIFY` sends changes as they happen, between commands too: EXISTS, EXPUNGE (VANISHED with QRESYNC) and FETCH
for the selected mailbox, with the attributes MessageNew asks for, and one STATUS per changed mailbox per delivery
(MESSAGES, UIDNEXT, UIDVALIDITY, UNSEEN, HIGHESTMODSEQ with CONDSTORE) for the others. MailboxName and
SubscriptionChange give LIST (with OLDNAME on rename, `\NonExistent` on delete), the metadata events give METADATA
for changes made through SETMETADATA. `AnnotationChange` is refused with `NO [BADEVENT ...]` (no ANNOTATE), and
`INBOXES` means `PERSONAL`. A client's own changes are not reported.

`IMAP4rev2` (RFC 9051) is advertised next to `IMAP4rev1`, and a session stays IMAP4rev1 until the client sends
`ENABLE IMAP4rev2`. After that: no `RECENT` responses, no `\Recent` flag and no `UNSEEN` code; SEARCH answers with
ESEARCH (`RETURN (ALL)` when no RETURN is given); SELECT and EXAMINE add a LIST response for the mailbox and
`OK [CLOSED]` when they replace a selected one; unsolicited FETCH responses carry the UID; mailbox names are UTF-8
in both directions (as with `UTF8=ACCEPT`) and a new name has to be in NFC; and a failed command gets the
RFC 5530 code (`ALREADYEXISTS`, `NONEXISTENT`, `CANNOT`) where one fits. `STATUS DELETED` and `STATUS DELETED-STORAGE` (RFC 9208, in units of 1024 octets) work in every session.
The keys and items IMAP4rev2 dropped (`SEARCH RECENT/NEW/OLD`, `STATUS RECENT`, `RFC822*`, `LSUB`, `CHECK`) are
still accepted.

Not supported: `CATENATE`, `URLAUTH`, `CONTEXT=SEARCH`/`CONTEXT=SORT`, `LIST-METADATA`,
`SAVELIMIT`, `JMAPACCESS`, SCRAM logins.

## Server options added by the fork

| Option | Effect |
|---|---|
| `WithOAuthLogin()` | OAuth 2.0 bearer login, see above. |
| `WithLoginRequiresTLS()` | No password login before TLS. |
| `WithMessageLimit(n)` | RFC 9738 message limit. Opt-in: a client that does not know it only sees the newest n messages. |
| `WithDisableIMAPUnauthenticate()` | Turns UNAUTHENTICATE off. |
| `WithDisableAppendValidation()` | APPEND stores messages that fail the RFC 5322 header checks (old mail without `Date`, for imports). By default they are refused with `NO`. |
| `WithNamespaces(imap.Namespaces)` | What NAMESPACE lists (personal, other users, shared). Default: `(("" "/")) NIL NIL`. |
| `WithACLEnforcement()` | Commands check the rights from `GetMyMailboxRights` (RFC 4314 section 4) and answer `NO [NOPERM]` when a right is missing. By default rights are only reported. |
| `WithGmailExtension()` | Gmail labels and message/thread IDs, see above. `X-GM-MSGID` is a 64-bit FNV-1a hash of the remote message ID (`imap.GmailMessageID`), the same in every mailbox. |
| `WithNotifyLimit(n)` | How many changes a NOTIFY session keeps before it delivers them (default 10000). Past it the session gets `* OK [NOTIFICATIONOVERFLOW]` and NOTIFY is off, as after `NOTIFY NONE`. |
| `WithGluonIDHeader()` | Stores each message with an `X-Pm-Gluon-Id` header holding its internal ID, as upstream does. Clients see the header, and a message a client downloads and appends again (a copy by re-upload) is recognised instead of created twice. Off by default. |
| `WithCopyFromReadOnly()` | COPY and UID COPY work in a mailbox opened with EXAMINE or selected read-only, as RFC 3501 allows; MOVE and STORE are still refused. Leave it off if your connector moves a message when it is added to another mailbox. |
| `WithXList()` | Gmail XLIST, see above. |
| `WithCompress()` | COMPRESS=DEFLATE, see above. |
| `WithQuotaResources(names...)` | The quota resources advertised as `QUOTA=RES-<name>` (RFC 9208): give the resource names your connector's `GetQuota` reports. Default: `STORAGE`. |
| `WithDatabaseVacuum()` | Rebuilds a database made by an older Gluon once, at user load, so it gives the space of deleted mail back to the disk. New databases do this on their own. |

## The connector

Your backend implements `connector.Connector`. Besides upstream's methods, the fork requires: `AuthorizeToken`,
`CreateMessages`, `CreateSpecialUseMailbox`, `SetMailboxSubscribed`, `AddOrUpdateMessageFlags`, `RemoveMessageFlags`,
`SearchMessages`, `GetQuota`, `GetQuotaRoot`, `SetQuotaLimits`, `GetMailboxACL`, `SetMailboxACL`, `ListMailboxRights`,
`GetMyMailboxRights`, `GetMetadata`, `SetMetadata`. `connector.Dummy` implements all of them and is the reference.

Optional interfaces, found by type assertion (a connector without them keeps compiling):

| Interface | Used for |
|---|---|
| `connector.GmailLabelConnector` | Gmail labels (`MarkMessagesWithGmailLabels`, `GetGmailLabels`, `GetGmailLabelMailboxID`). Labels mean whatever your backend says. |
| `connector.GmailThreadConnector` | Gmail thread IDs (`GetGmailThreadIDs`, one call per command for all its messages). Without it, a message's `X-GM-THRID` is its `X-GM-MSGID`. |
| `connector.NamespaceConnector` | Namespaces per user (`GetNamespaces`), e.g. shared mailboxes only for users who have shares. |

Shared and other users' mailboxes are ordinary mailboxes the connector creates under the prefixes it gives in
NAMESPACE (for example `Shared/Support`); Gluon hardcodes no prefix. With `WithACLEnforcement()`, the rights the
connector returns decide what a user may do in them.

## Storage

- Database schema v5: v4 stores remote message IDs as text, v5 adds mod-sequences for CONDSTORE/QRESYNC. Migrations
  run when a user is loaded. An older Gluon refuses a migrated database.
- Message files are kept in subfolders (`<user dir>/<first 2 characters of the id>/<id>`). A store written by an older
  Gluon is moved into this layout in the background, one file at a time. Do not downgrade afterwards: an older Gluon
  only reads the flat layout.
- SQLite: 8 MB page cache; new databases use incremental auto-vacuum and reclaim the space of deleted mail right away.
- Messages are stored and served byte for byte as the connector or client gave them. Upstream adds an `X-Pm-Gluon-Id`
  header to each one; here that is `WithGluonIDHeader()`. Messages stored with the header by an older Gluon keep it.

## Testing

`go test ./...` (cgo, for SQLite). `benchmarks/imaptest/run-wsl.sh` runs Dovecot ImapTest against `./demo`; the
results and the known conformance gaps are in `benchmarks/imaptest/RESULTS.md`.

ImapTest's scripted tests: 60 of 64 pass against a demo with `WithDisableAppendValidation()`, `notify` included (10
more are skipped because they need a capability Gluon does not advertise). The other 4 fail by decision or because the
test disagrees with the RFC: CREATE subscribing the new mailbox (subscribe, listext), UIDBATCHES ranges written highest first as
RFC 10022 does, and an empty BINARY part sent as `""` instead of `{0}`.

Conformance fixes over upstream, all checked by ImapTest:

- ENVELOPE: address groups, source routes and names from comments (RFC 3501 7.4.2).
- MIME: section numbers per RFC 3501 6.4.5, `multipart/digest` defaults, boundaries with trailing spaces, embedded
  `message/rfc822` in BODYSTRUCTURE, base64 with whitespace.
- SORT and THREAD: base subject (RFC 5256), `DISPLAYFROM`, group names for FROM/TO/CC, ESORT ranges.
- `\Recent` after COPY and MOVE, FLAGS/PERMANENTFLAGS announced when a new keyword appears, `RECURSIVEMATCH`, `N:*`
  past the end (it means the last message), RFC 2047 words in an unknown charset kept as written.

# Demo

The demo server can be started with:

```
$ GLUON_LOG_LEVEL=trace go run demo/demo.go
DEBU[0000] Applying update                               update="MailboxCreated: Mailbox.ID = 0, Mailbox.Name = INBOX" user-id=ac8970c5-cdb7-4043-ad85-ad9b9defcfb8
DEBU[0000] Applying update                               update="MessagesCreated: MessageCount=0 Messages=[]" user-id=ac8970c5-cdb7-4043-ad85-ad9b9defcfb8
INFO[0000] User added to server                          userID=ac8970c5-cdb7-4043-ad85-ad9b9defcfb8
DEBU[0000] Applying update                               update="MailboxCreated: Mailbox.ID = 0, Mailbox.Name = INBOX" user-id=a51fad46-9bde-462a-a467-6c30f9a40a63
DEBU[0000] Applying update                               update="MessagesCreated: MessageCount=0 Messages=[]" user-id=a51fad46-9bde-462a-a467-6c30f9a40a63
INFO[0000] User added to server                          userID=a51fad46-9bde-462a-a467-6c30f9a40a63
INFO[0000] Server is listening on 127.0.0.1:1143
```

By default, the demo server includes two demo users, both with password `pass`.
The first has addresses `user1@example.com` and `alias1@example.com`.
The second has addresses `user2@example.com` and `alias2@example.com`.

Once started, connect to the demo server with an email client (e.g. thunderbird) or via telnet:

```
$ telnet 127.0.0.1 1143
Trying 127.0.0.1...
Connected to localhost.
Escape character is '^]'.
* OK [CAPABILITY IDLE IMAP4rev1 MOVE UIDPLUS UNSELECT]  00.00.00 - gluon session ID 2
tag login user1@example.com pass
tag OK [CAPABILITY IDLE IMAP4rev1 MOVE UIDPLUS UNSELECT] Logged in
tag append inbox (\Seen) {14}
+ Ready
To: user@pm.me
tag OK [APPENDUID 1 1] APPEND
tag select inbox
* FLAGS (\Answered \Deleted \Flagged \Seen)
* 1 EXISTS
* 1 RECENT
* OK [PERMANENTFLAGS (\Answered \Deleted \Flagged \Seen)] Flags permitted
* OK [UIDNEXT 2] Predicted next UID
* OK [UIDVALIDITY 1] UIDs valid
tag OK [READ-WRITE] SELECT
tag fetch 1:* (UID BODY.PEEK[])
* 1 FETCH (UID 1 BODY[] {14}
To: user@pm.me)
tag OK command completed in 1.030958ms
```

# Changing DB schema

Do not forget to re-generate ent code after changing the DB schema in `./internal/db/ent/schema`.

```
pushd ./internal/db/ent && go generate . && popd

```
