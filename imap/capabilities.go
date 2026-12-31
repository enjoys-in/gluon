package imap

type Capability string

const (
	IMAP4rev1            Capability = `IMAP4rev1`
	IMAP4rev2            Capability = `IMAP4rev2`
	StartTLS             Capability = `STARTTLS`
	LoginDisabled        Capability = `LOGINDISABLED`
	IDLE                 Capability = `IDLE`
	UNSELECT             Capability = `UNSELECT`
	UIDPLUS              Capability = `UIDPLUS`
	MOVE                 Capability = `MOVE`
	ID                   Capability = `ID`
	AUTHPLAIN            Capability = `AUTH=PLAIN`
	QUOTA                Capability = `QUOTA`
	SORT                 Capability = `SORT`
	ThreadReferences     Capability = `THREAD=REFERENCES`
	ThreadOrderedSubject Capability = `THREAD=ORDEREDSUBJECT`
	NAMESPACE            Capability = `NAMESPACE`
	CHILDREN             Capability = `CHILDREN`
	SpecialUse           Capability = `SPECIAL-USE`
	ListExtended         Capability = `LIST-EXTENDED`
	ListStatus           Capability = `LIST-STATUS`
	ESEARCH              Capability = `ESEARCH`
	LiteralPlus          Capability = `LITERAL+`
	SASLIR               Capability = `SASL-IR`
	UNAUTHENTICATE       Capability = `UNAUTHENTICATE`
	StatusSize           Capability = `STATUS=SIZE`
	WITHIN               Capability = `WITHIN`
	ESORT                Capability = `ESORT`
	SortDisplay          Capability = `SORT=DISPLAY`
	SEARCHRES            Capability = `SEARCHRES`
	CreateSpecialUse     Capability = `CREATE-SPECIAL-USE`
	MULTIAPPEND          Capability = `MULTIAPPEND`
	UIDBatches           Capability = `UIDBATCHES`
	PREVIEW              Capability = `PREVIEW`
	OBJECTID             Capability = `OBJECTID`
	QUOTASET             Capability = `QUOTASET`
	AUTHOAuthBearer      Capability = `AUTH=OAUTHBEARER`
	AUTHXOAuth2          Capability = `AUTH=XOAUTH2`
	ACL                  Capability = `ACL`
	ACLNewRights         Capability = `RIGHTS=texk`
	METADATA             Capability = `METADATA`
	BINARY               Capability = `BINARY`
	ENABLE               Capability = `ENABLE`
	UTF8Accept           Capability = `UTF8=ACCEPT`
	MessageLimit         Capability = `MESSAGELIMIT`
	UIDOnly              Capability = `UIDONLY`
	CONDSTORE            Capability = `CONDSTORE`
	QRESYNC              Capability = `QRESYNC`
	XGMEXT1              Capability = `X-GM-EXT-1`
	NOTIFY               Capability = `NOTIFY`
	XLIST                Capability = `XLIST`
	CompressDeflate      Capability = `COMPRESS=DEFLATE`
)

func IsCapabilityAvailableBeforeAuth(c Capability) bool {
	switch c {
	case IMAP4rev1, IMAP4rev2, StartTLS, LoginDisabled, IDLE, ID, AUTHPLAIN, LiteralPlus, SASLIR, AUTHOAuthBearer, AUTHXOAuth2, XGMEXT1:
		return true
	case UNSELECT, UIDPLUS, MOVE, QUOTA, SORT, ThreadReferences, ThreadOrderedSubject, NAMESPACE,
		CHILDREN, SpecialUse, ListExtended, ListStatus, ESEARCH, UNAUTHENTICATE, StatusSize, WITHIN, ESORT, SortDisplay, SEARCHRES, CreateSpecialUse, MULTIAPPEND, UIDBatches, PREVIEW, OBJECTID, QUOTASET, ACL, ACLNewRights, METADATA, BINARY, ENABLE, UTF8Accept, UIDOnly, CONDSTORE, QRESYNC, NOTIFY, XLIST, CompressDeflate:
		return false
	}

	return false
}
