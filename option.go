package gluon

import (
	"crypto/tls"
	"io"
	"time"

	"github.com/ProtonMail/gluon/async"
	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/connectioncounter"
	"github.com/ProtonMail/gluon/imap/connectionlimiter"
	"github.com/ProtonMail/gluon/internal/db_impl/sqlite3"
	"github.com/ProtonMail/gluon/internal/unleash"
	limits2 "github.com/ProtonMail/gluon/limits"
	"github.com/ProtonMail/gluon/observability"
	"github.com/ProtonMail/gluon/profiling"
	"github.com/ProtonMail/gluon/reporter"
	"github.com/ProtonMail/gluon/store"
	"github.com/ProtonMail/gluon/version"
)

// Option represents a type that can be used to configure the server.
type Option interface {
	config(*serverBuilder)
}

// WithDelimiter instructs the server to use the given path delimiter instead of the default ('/').
func WithDelimiter(delimiter string) Option {
	return &withDelimiter{
		delimiter: delimiter,
	}
}

type withDelimiter struct {
	delimiter string
}

func (opt withDelimiter) config(builder *serverBuilder) {
	builder.delim = opt.delimiter
}

// WithLoginJailTime instructs the server to use the given login jail time.
func WithLoginJailTime(loginJailTime time.Duration) Option {
	return &withLoginJailTime{
		loginJailTime: loginJailTime,
	}
}

func (opt withLoginJailTime) config(builder *serverBuilder) {
	builder.loginJailTime = opt.loginJailTime
}

type withLoginJailTime struct {
	loginJailTime time.Duration
}

// WithTLS instructs the server to use the given TLS config.
func WithTLS(cfg *tls.Config) Option {
	return &withTLS{
		cfg: cfg,
	}
}

type withTLS struct {
	cfg *tls.Config
}

func (opt withTLS) config(builder *serverBuilder) {
	builder.tlsConfig = opt.cfg
}

// WithIdleBulkTime instructs the server to use the given IDLE bulk time.
func WithIdleBulkTime(idleBulkTime time.Duration) Option {
	return &withIdleBulkTime{
		idleBulkTime: idleBulkTime,
	}
}

type withIdleBulkTime struct {
	idleBulkTime time.Duration
}

func (opt withIdleBulkTime) config(builder *serverBuilder) {
	builder.idleBulkTime = opt.idleBulkTime
}

// WithLogger instructs the server to write incoming and outgoing IMAP communication to the given io.Writers.
func WithLogger(in, out io.Writer) Option {
	return &withLogger{
		in:  in,
		out: out,
	}
}

type withLogger struct {
	in, out io.Writer
}

func (opt withLogger) config(builder *serverBuilder) {
	builder.inLogger = opt.in
	builder.outLogger = opt.out
}

type withVersionInfo struct {
	versionInfo version.Info
}

func (vi *withVersionInfo) config(builder *serverBuilder) {
	builder.versionInfo = vi.versionInfo
}

func WithVersionInfo(
	vmajor, vminor, vpatch int,
	name, vendor, supportURL string,
) Option {
	return &withVersionInfo{
		versionInfo: version.Info{
			Name: name,
			Version: version.Version{
				Major: vmajor,
				Minor: vminor,
				Patch: vpatch,
			},
			Vendor:     vendor,
			SupportURL: supportURL,
		},
	}
}

type withCmdExecProfiler struct {
	builder profiling.CmdProfilerBuilder
}

func (c *withCmdExecProfiler) config(builder *serverBuilder) {
	builder.cmdExecProfBuilder = c.builder
}

// WithCmdProfiler allows a specific CmdProfilerBuilder to be set for the server's execution.
func WithCmdProfiler(builder profiling.CmdProfilerBuilder) Option {
	return &withCmdExecProfiler{builder: builder}
}

type withStoreBuilder struct {
	builder store.Builder
}

func (w *withStoreBuilder) config(builder *serverBuilder) {
	builder.storeBuilder = w.builder
}

func WithStoreBuilder(builder store.Builder) Option {
	return &withStoreBuilder{builder: builder}
}

type withDataDir struct {
	path string
}

func (w *withDataDir) config(builder *serverBuilder) {
	builder.dataDir = w.path
}

func WithDataDir(path string) Option {
	return &withDataDir{path: path}
}

type withDatabaseDir struct {
	path string
}

func (w *withDatabaseDir) config(builder *serverBuilder) {
	builder.databaseDir = w.path
}

func WithDatabaseDir(path string) Option {
	return &withDatabaseDir{path: path}
}

type withReporter struct {
	reporter reporter.Reporter
}

func (w *withReporter) config(builder *serverBuilder) {
	builder.reporter = w.reporter
}

func WithReporter(reporter reporter.Reporter) Option {
	return &withReporter{reporter: reporter}
}

type withDisableParallelism struct{}

func (withDisableParallelism) config(builder *serverBuilder) {
	builder.disableParallelism = true
}

func WithDisableParallelism() Option {
	return &withDisableParallelism{}
}

type withPanicHandler struct {
	panicHandler async.PanicHandler
}

func (opt *withPanicHandler) config(builder *serverBuilder) {
	builder.panicHandler = opt.panicHandler
}

func WithPanicHandler(panicHandler async.PanicHandler) Option {
	return &withPanicHandler{panicHandler}
}

type withIMAPLimits struct {
	limits limits2.IMAP
}

func (w withIMAPLimits) config(builder *serverBuilder) {
	builder.imapLimits = w.limits
}

func WithIMAPLimits(limits limits2.IMAP) Option {
	return &withIMAPLimits{
		limits: limits,
	}
}

type withDisableIMAPAuthenticate struct{}

func (withDisableIMAPAuthenticate) config(builder *serverBuilder) {
	builder.disableIMAPAuthenticate = true
}

func WithDisableIMAPAuthenticate() Option {
	return &withDisableIMAPAuthenticate{}
}

type withDisableIMAPUnauthenticate struct{}

func (withDisableIMAPUnauthenticate) config(builder *serverBuilder) {
	builder.disableUnauthenticate = true
}

// WithDisableIMAPUnauthenticate disables the IMAP UNAUTHENTICATE command, with which a client returns its connection
// to the not authenticated state to log in again.
func WithDisableIMAPUnauthenticate() Option {
	return &withDisableIMAPUnauthenticate{}
}

type withDisableAppendValidation struct{}

func (withDisableAppendValidation) config(builder *serverBuilder) {
	builder.disableAppendValidation = true
}

// WithDisableAppendValidation lets APPEND store messages whose header fields fail the RFC 5322 checks (a missing
// Date or From field, an unparsable From or Sender), such as old mail being imported. By default such a message is
// refused with NO.
func WithDisableAppendValidation() Option {
	return &withDisableAppendValidation{}
}

type withNamespaces struct {
	namespaces imap.Namespaces
}

func (opt withNamespaces) config(builder *serverBuilder) {
	builder.namespaces = opt.namespaces
}

// WithNamespaces sets the namespaces the NAMESPACE command lists (RFC 2342). Without it, or for a nil list, the
// user's own mailboxes have the empty prefix and the server's delimiter, and there are no namespaces of other users
// or shared ones. A connector that implements connector.NamespaceConnector replaces them per user.
func WithNamespaces(namespaces imap.Namespaces) Option {
	return &withNamespaces{namespaces: namespaces}
}

type withACLEnforcement struct{}

func (withACLEnforcement) config(builder *serverBuilder) {
	builder.aclEnforcement = true
}

// WithACLEnforcement makes the server check the rights the connector gives the user on a mailbox in
// GetMyMailboxRights before a command uses it (RFC 4314 section 4). A mailbox without the "l" right is not listed,
// one without "r" cannot be selected, and one without any of "i", "e", "s", "w" or "t" is selected read-only. A
// command that needs a right the user does not have is answered NO [NOPERM]. By default the rights are only reported.
func WithACLEnforcement() Option {
	return &withACLEnforcement{}
}

type withDatabaseVacuum struct{}

func (withDatabaseVacuum) config(builder *serverBuilder) {
	builder.dbCI = sqlite3.NewBuilder(sqlite3.Vacuum())
}

// WithDatabaseVacuum rebuilds each user's database once, when the user is loaded, if it was made before Gluon gave the
// space of deleted messages back to the disk. Databases made since then do that on their own. The rebuild can take a
// few seconds for a large database and needs free disk space about the size of the file. WithDBClient replaces it.
func WithDatabaseVacuum() Option {
	return &withDatabaseVacuum{}
}

type withGluonIDHeader struct{}

func (withGluonIDHeader) config(builder *serverBuilder) {
	builder.gluonIDHeader = true
}

// WithGluonIDHeader stores every message with an X-Pm-Gluon-Id header holding its internal ID, as upstream Gluon does.
// Clients then see the header, and a message a client downloads and appends again (to copy it) is recognised and not
// created twice. By default messages are stored and served as the connector or client gave them.
func WithGluonIDHeader() Option {
	return &withGluonIDHeader{}
}

type withMessageLimit struct {
	limit int
}

func (opt withMessageLimit) config(builder *serverBuilder) {
	builder.messageLimit = opt.limit
}

// WithMessageLimit limits how many messages one IMAP command processes and advertises the limit as MESSAGELIMIT
// (RFC 9738). SEARCH, FETCH, STORE, MOVE and UID EXPUNGE then work on the messages with the highest UIDs and tell the
// client where they stopped; COPY and an APPEND of several messages that are over the limit fail. Clients that do not
// know the extension only see the newest messages, so it is off by default. The RFC asks for a limit of at least 1000.
func WithMessageLimit(limit int) Option {
	return &withMessageLimit{limit: limit}
}

type withNotifyLimit struct {
	limit int
}

func (opt withNotifyLimit) config(builder *serverBuilder) {
	builder.notifyLimit = opt.limit
}

// WithNotifyLimit sets how many changes a session that uses NOTIFY (RFC 5465) keeps before it delivers them: changed
// mailboxes, mailbox and metadata events, and new messages whose attributes MessageNew asks for. Past the limit the
// session answers * OK [NOTIFICATIONOVERFLOW] and turns NOTIFY off. The default is 10000.
func WithNotifyLimit(limit int) Option {
	return &withNotifyLimit{limit: limit}
}

type withLoginRequiresTLS struct{}

func (withLoginRequiresTLS) config(builder *serverBuilder) {
	builder.loginRequiresTLS = true
}

// WithLoginRequiresTLS refuses LOGIN and AUTHENTICATE on a connection until it is encrypted, by serving it over TLS
// or by STARTTLS (RFC 3501 6.2.3, RFC 8314). Until then the server advertises LOGINDISABLED instead of its AUTH=
// mechanisms and answers a login with NO [PRIVACYREQUIRED]. Without WithTLS no plain connection can log in.
func WithLoginRequiresTLS() Option {
	return &withLoginRequiresTLS{}
}

type withGmailExtension struct{}

func (withGmailExtension) config(builder *serverBuilder) {
	builder.gmailExtension = true
}

// WithGmailExtension offers the Gmail X-GM-EXT-1 extension: X-GM-LABELS in FETCH, STORE and SEARCH, and X-GM-EXT-1 in
// CAPABILITY before and after login. The connector keeps the labels by implementing connector.GmailLabelConnector;
// without it, X-GM-LABELS commands fail with connector.ErrGmailLabelsNotSupported. X-GM-MSGID and X-GM-THRID are
// offered in FETCH and SEARCH: the message ID is imap.GmailMessageID of the message, and the thread ID comes from
// connector.GmailThreadConnector, or is the message ID without it. X-GM-RAW is answered BAD. Without this option,
// X-GM-EXT-1 is not advertised and X-GM-LABELS, X-GM-MSGID and X-GM-THRID are answered BAD.
func WithGmailExtension() Option {
	return &withGmailExtension{}
}

type withOAuthLogin struct{}

func (withOAuthLogin) config(builder *serverBuilder) {
	builder.oauthLogin = true
}

// WithOAuthLogin lets clients log in with an OAuth 2.0 bearer token, through the OAUTHBEARER and XOAUTH2 mechanisms
// of AUTHENTICATE. The connector checks the token in AuthorizeToken.
func WithOAuthLogin() Option {
	return &withOAuthLogin{}
}

type withUIDValidityGenerator struct {
	generator imap.UIDValidityGenerator
}

func (w withUIDValidityGenerator) config(builder *serverBuilder) {
	builder.uidValidityGenerator = w.generator
}

func WithUIDValidityGenerator(generator imap.UIDValidityGenerator) Option {
	return &withUIDValidityGenerator{generator: generator}
}

type withDBClient struct {
	ci db.ClientInterface
}

func (w withDBClient) config(builder *serverBuilder) {
	builder.dbCI = w.ci
}

func WithDBClient(ci db.ClientInterface) Option {
	return &withDBClient{ci: ci}
}

type withObservabilitySender struct {
	sender observability.Sender
}

func (w withObservabilitySender) config(builder *serverBuilder) {
	builder.observabilitySender = w.sender
}

func WithObservabilitySender(sender observability.Sender, imapErrorType, messageErrorType, otherErrorType int) Option {
	observability.SetupMetricTypes(imapErrorType, messageErrorType, otherErrorType)
	return &withObservabilitySender{sender: sender}
}

type withConnectionRollingCounter struct {
	rollingConnectionCounter *connectioncounter.RollingCounter
}

func (w withConnectionRollingCounter) config(builder *serverBuilder) {
	builder.connectionRollingCounter = w.rollingConnectionCounter
}

func WithConnectionRollingCounter(connectionLimitThreshold, observabilityThreshold, numberOfBuckets int, thresholdCheckInterval time.Duration) Option {
	return &withConnectionRollingCounter{
		rollingConnectionCounter: connectioncounter.NewRollingCounter(
			connectionLimitThreshold,
			observabilityThreshold,
			numberOfBuckets,
			thresholdCheckInterval,
		),
	}
}

type withFeatureFlagProvider struct {
	featureFlagProvider unleash.FeatureFlagValueProvider
}

func (w withFeatureFlagProvider) config(builder *serverBuilder) {
	builder.featureFlagProvider = w.featureFlagProvider
}

func WithFeatureFlagProvider(featureFlagProvider unleash.FeatureFlagValueProvider) Option {
	return &withFeatureFlagProvider{
		featureFlagProvider: featureFlagProvider,
	}
}

type withConnectionLimiter struct {
	limiter connectionlimiter.ConnectionLimiter
}

func (w withConnectionLimiter) config(builder *serverBuilder) {
	builder.connectionLimiter = w.limiter
}

func WithConnectionLimiter(limits, fallbackLimits connectionlimiter.Limits) Option {
	return &withConnectionLimiter{
		limiter: connectionlimiter.NewConnectionLimiter(limits, fallbackLimits),
	}
}

type withCopyFromReadOnly struct{}

func (withCopyFromReadOnly) config(builder *serverBuilder) {
	builder.copyFromReadOnly = true
}

// WithCopyFromReadOnly lets COPY and UID COPY copy messages out of a mailbox opened with EXAMINE or selected read-only,
// as RFC 3501 allows. MOVE and STORE are still refused there. Leave it off if the connector moves a message when it is
// added to another mailbox (exclusive folders), since the copy would then take it out of the read-only mailbox.
func WithCopyFromReadOnly() Option {
	return &withCopyFromReadOnly{}
}

type withXList struct{}

func (withXList) config(builder *serverBuilder) {
	builder.xlist = true
}

// WithXList offers Gmail's XLIST command, which older clients use instead of SPECIAL-USE. It lists mailboxes like LIST,
// with \Inbox on INBOX and Gmail's names for the special-use attributes: \AllMail, \Spam and \Starred for \All, \Junk
// and \Flagged.
func WithXList() Option {
	return &withXList{}
}

type withCompress struct{}

func (withCompress) config(builder *serverBuilder) {
	builder.compress = true
}

// WithCompress offers COMPRESS=DEFLATE (RFC 4978): after login a client can have the rest of the connection compressed
// in both directions.
func WithCompress() Option {
	return &withCompress{}
}

type withQuotaResources struct {
	names []string
}

func (opt withQuotaResources) config(builder *serverBuilder) {
	builder.quotaResources = append([]string{}, opt.names...)
}

// WithQuotaResources sets the quota resources the server advertises as QUOTA=RES-<name> (RFC 9208): the resource
// names the connector's GetQuota and GetQuotaRoot report. The default is STORAGE. With STORAGE, STATUS answers
// DELETED-STORAGE; with MESSAGE, DELETED (both are always accepted).
func WithQuotaResources(names ...string) Option {
	return &withQuotaResources{names: names}
}
