# ImapTest results

For upstream issue ProtonMail/gluon#302. Reproduce with `run-wsl.sh build` then `run-wsl.sh all`.

- Date: 2026-12-31
- gluon: `12efb3d` (branch `feat/storage-labels-shared`). Other work was going on in the same
  checkout and was built in, not committed: at least `store/disk.go`, possibly more (not verified).
- Dovecot core: main `c8a08d3` (2026-12-31). ImapTest: main `a0c8136` (2026-12-30). Neither has a
  release version string in a git checkout (`0.0.0-…+<commit>`).
- Host: WSL2 Ubuntu 26.04, gcc 15.2, Go 1.26.12. Server: `./demo` (dummy connector), built for Linux
  and run inside WSL. A demo on the Windows host was not tested: the Windows firewall drops
  connections from WSL2 (NAT mode).
- Every scripted test runs against a new demo with an empty data dir.

## Re-run without the X-Pm-Gluon-Id header (2026-12-31)

Gluon no longer adds the header unless `WithGluonIDHeader()` is set, so served bodies are byte for byte what was
appended. fetch-body-mime, fetch-binary-mime and the fetch-body-message-rfc822 tests now pass.

| demo build | pass | fail | skipped |
|---|---|---|---|
| `default` | 34 (was 29) | 29 (was 34) | 11 |
| `lenient` | 59 (was 54) | 4 (was 9) | 11 |

Still failing with `lenient`: subscribe, listext, uidbatches and append-binary, for the reasons in the table below.

With NOTIFY advertised (branch `feat/notify`) the `notify` test runs too and passes: `lenient` 60 pass, 4 fail,
10 skipped; `default` 35 pass, 29 fail, 10 skipped.

## Re-run after the conformance fixes (2026-12-31, branch `fix/imaptest-conformance`, at `3045d11`)

| demo build | pass | fail | skipped |
|---|---|---|---|
| `default` | 29 (was 22) | 34 (was 41) | 11 |
| `lenient` | 53 (was 31) | 10 (was 32) | 11 |

`sort-addresses` was fixed after this run (`a6c8a23`, a group sorts by its name), so `lenient` is 54/9 on the branch head.
The `default` failures that pass with `lenient` are tests whose mbox lacks From or Date (APPEND refuses them by default).

Still failing with `lenient`, by decision or because the test is not what the RFC says:

| test | reason |
|---|---|
| fetch-body-mime, fetch-binary-mime, first command of each fetch-body-message-rfc822* | the `X-Pm-Gluon-Id` header gluon adds to stored messages (kept: it is how gluon recognises a re-appended message); every part and section check now passes |
| subscribe, listext | CREATE subscribes the new mailbox (kept: clients rely on it); everything else in both tests passes |
| uidbatches | ImapTest expects ranges as `1:6`; RFC 10022 sections 3.1.1/3.1.2 write them highest first (`6:1`), as gluon does. Gluon also accepts batch sizes from 10 (the RFC requires at least 500 to be supported) |
| append-binary | an empty part is sent as `""` where ImapTest wants `{0}`; same value |

The stress run had no server errors except two APPENDs refused for an RFC 2047 word in an unknown charset; that is fixed
(`472d5c4`, the word is kept as written).

## First run (before the fixes)

## Scripted tests (`test=` mode, imaptest/src/tests, 74 tests)

| demo build | pass | fail | skipped (capability not advertised) |
|---|---|---|---|
| `default`: `./demo` as it is | 22 | 41 | 11 |
| `lenient`: `./demo` + `WithDisableAppendValidation()` | 31 | 32 | 11 |

The demo did not crash in any of these runs.

Skipped: catenate, catenate-multiappend (CATENATE), notify (NOTIFY), search-context-update 1-3,
search-partial, sort-partial (CONTEXT=SEARCH/SORT), urlauth, urlauth-binary, urlauth2 (URLAUTH).
`tests/broken/` is not run: imaptest marks it as timezone dependent.

Fail with `default` only: nil, search-body, search-date, search-size, select, sort-arrival, sort-size,
thread4, thread8. Their mbox files have no From or Date header, so the APPEND during setup gets
`NO invalid rfc5322 message: Required header field ...`.

Fail with both builds (expected vs got, short):

| test | reason |
|---|---|
| fetch-body-mime, fetch-binary-mime, first command of each fetch-body-message-rfc822* test | `BODY[]`/`BINARY[]` start with an added `X-Pm-Gluon-Id:` header; `BINARY.SIZE[]` is 655, expected 602 |
| fetch-body-message-rfc822, -x2, -mime | top-level `Content-Type: message/rfc822`: `BODY[TEXT]` gives the inner body, expected the whole inner message; `BODY[1.1]` gives the whole inner message, expected its body; `BODY[1.2]` gets `NO no such parts exists` |
| fetch-binary-mime-base64 | base64 part with spaces/tabs around lines: `NO illegal base64 data at input byte 0`, expected decoded text |
| fetch, search-sets | `UID FETCH 100:* UID` / `SEARCH UID 100:*` with UIDNEXT below 100 return nothing; RFC 3501 says `N:*` includes the last message |
| fetch-envelope | groups are flattened: expected `(NIL NIL "group" NIL)…(NIL NIL NIL NIL)` markers; `user@domain (Real Name)` gives name NIL, expected "Real Name" |
| search-header, search-addresses | `SEARCH HEADER Subject ""` matches messages without a Subject header, expected only those that have it; one address with comments not matched by `SEARCH FROM` |
| atoms | `SELECT foo[` gets `BAD expected CR`, expected `NO` (`[` is a valid atom char); the same for `LIST "" …[}%*` |
| copy | after COPY, NOOP gives `* n EXISTS` without `* n RECENT` and the copies lack `\Recent`; FETCH FLAGS shows keywords never announced in a `FLAGS` response |
| subscribe, listext | CREATE subscribes the new mailbox; `LSUB "" a/%` with only `a/b/c` subscribed does not return `a/b` with `\Noselect` |
| esearch-condstore | `SEARCH RETURN (MIN) MODSEQ …` gives the highest modseq of all matches (8), expected the modseq of the MIN message (6) |
| esort | `SORT RETURN (ALL)` gives `1,2,3,4,5`, expected `1:5` (same set, not compressed) |
| uidbatches | ranges sent as `6:1`, test expects `1:6`; `UIDBATCHES 1 100:100` gets `NO [TOOFEW] the batch size is smaller than 10`. Which form the current draft needs was not checked |
| append-binary | empty part returned as `""`, test expects `{0}` literal (same value) |
| sort-addresses | `SORT (FROM)` sorts by whole address, RFC 5256 sorts by mailbox (local part) only: expected `3 1 2`, got `3 2 1` |
| sort-date | messages without Date should sort by INTERNALDATE: expected `1 3 7 5 2 4 6`, got `5 7 1 3 2 4 6` |
| sort-subject, sort-display-from, sort-display-to | order differs from RFC 5256 / RFC 5957 (base subject, display name rules) |
| thread, thread2, thread3, thread5-7 | THREAD REFERENCES drops messages that share a Message-ID (`(1)(2)` expected, `(2)` got) and builds different trees |
| thread-orderedsubject, -2 | THREAD ORDEREDSUBJECT threads are in a different order |

Not counted above: imaptest also warns that EXAMINE's untagged `* OK [UIDNEXT n]` (and PERMANENTFLAGS,
UIDVALIDITY, MAILBOXID, UNSEEN) and MOVE's `* OK [COPYUID …]` have no text after `]`; RFC 3501 needs text.

Fixed since this run (not re-run through ImapTest yet, covered by Go tests):

- `fetch`, `search-sets`: `UID` ranges `N:*` past the end now include the last message (`a1fb55d`).
- `sort-addresses`: SORT FROM/TO/CC sort by the mailbox (local part) of the first address.
- `sort-date`: SORT DATE uses the INTERNALDATE when Date is missing or unparsable; ARRIVAL is compared in UTC.

## Running all tests against one demo

The first run used one demo for all tests. The demo panicked during the fetch-body test:
`Failed to apply update MailboxCreated … unique constraint on mailboxes_v2.name`. The dummy connector
echoes each change back a second later; after imaptest's DELETE + CREATE of `imaptest`, the late
MailboxCreated for the deleted mailbox clashes with the new one, and the dummy connector panics on a
failed update. That is why every test gets its own demo.

## Stress run

`imaptest mbox=dovecot-crlf secs=60 clients=5 user=user1@example.com pass=pass` (default build).

| | Login | List | Status | Select | Fetch | Fetch2 | Store | Delete | Expunge | Append | Logout |
|---|---|---|---|---|---|---|---|---|---|---|---|
| total in 60 s | 2393 | 1165 | 1216 | 2393 | 2387 | 3415 | 1021 | 1301 | 2387 | 1540 | 2393 |
| ms/cmd (last 10 s) | 0 | 6 | 8 | 15 | 20 | 31 | 47 | 53 | 60 | 73 | 1 |

About 21,600 commands in 60 s (360/s). One error: `Message UID=58 has \Recent flag in multiple
sessions` (known; `main_test.go` ignores it too). No demo errors or panics. Numbers depend on the
machine and are not comparable across runs.

## Known gaps

- Not advertised, so not tested: CATENATE, URLAUTH, NOTIFY, CONTEXT=SEARCH/SORT (partial results).
- Advertised and failing after the re-run: only UIDBATCHES and BINARY, both explained in the re-run table. SORT,
  SORT=DISPLAY, THREAD=REFERENCES, THREAD=ORDEREDSUBJECT, ESORT and CONDSTORE (ESEARCH MODSEQ) now pass.
- QRESYNC, IMAP4rev2, UTF8, METADATA, QUOTA, ACL and OBJECTID are advertised, but the bundled tests
  barely touch them; not verified here.
- With `WithGluonIDHeader()` every message body served gets an `X-Pm-Gluon-Id` header, and the byte-exact
  BODY[]/BINARY[] tests fail. It is off by default.
- The dummy connector keeps no state across restarts; results for a real connector may differ.
