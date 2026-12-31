package response

import (
	"testing"

	"github.com/ProtonMail/gluon/imap"
	"github.com/stretchr/testify/assert"
)

func TestNamespace(t *testing.T) {
	assert.Equal(t, `* NAMESPACE (("" "/")) NIL NIL`, Namespace("/").String())
}

func TestNamespaceDotDelimiter(t *testing.T) {
	assert.Equal(t, `* NAMESPACE (("" ".")) NIL NIL`, Namespace(".").String())
}

func TestNamespaceBackslashDelimiterIsEscaped(t *testing.T) {
	assert.Equal(t, `* NAMESPACE (("" "\\")) NIL NIL`, Namespace(`\`).String())
}

func TestNamespaceNilDelimiter(t *testing.T) {
	assert.Equal(t, `* NAMESPACE (("" NIL)) NIL NIL`, Namespace("").String())
}

func TestNamespacesSharedAndOtherUsers(t *testing.T) {
	assert.Equal(t, `* NAMESPACE (("" "/")) (("Other Users/" "/")) (("Shared/" "/")("Public." "."))`, Namespaces(imap.Namespaces{
		Personal:   []imap.Namespace{{Delimiter: "/"}},
		OtherUsers: []imap.Namespace{{Prefix: "Other Users/", Delimiter: "/"}},
		Shared:     []imap.Namespace{{Prefix: "Shared/", Delimiter: "/"}, {Prefix: "Public.", Delimiter: "."}},
	}).String())
}

func TestNamespacesEmptyListsAreNIL(t *testing.T) {
	assert.Equal(t, `* NAMESPACE NIL NIL NIL`, Namespaces(imap.Namespaces{Personal: []imap.Namespace{}}).String())
}

func TestNamespacesPrefixIsQuoted(t *testing.T) {
	assert.Equal(t, `* NAMESPACE (("" "/")) NIL (("Team \"A\" \\ B/" "/"))`, Namespaces(imap.Namespaces{
		Personal: []imap.Namespace{{Delimiter: "/"}},
		Shared:   []imap.Namespace{{Prefix: `Team "A" \ B/`, Delimiter: "/"}},
	}).String())
}

func TestNamespacesPrefixWithControlCharacterIsLiteral(t *testing.T) {
	assert.Equal(t, "* NAMESPACE NIL NIL (({4}\r\na\tb/ \"/\"))", Namespaces(imap.Namespaces{
		Shared: []imap.Namespace{{Prefix: "a\tb/", Delimiter: "/"}},
	}).String())
}

func TestNamespacesUTF8PrefixIsQuoted(t *testing.T) {
	assert.Equal(t, `* NAMESPACE NIL NIL (("Geteilt-ä/" "/"))`, Namespaces(imap.Namespaces{
		Shared: []imap.Namespace{{Prefix: "Geteilt-ä/", Delimiter: "/"}},
	}).String())
}
