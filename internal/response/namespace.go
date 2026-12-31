package response

import (
	"strconv"
	"strings"

	"github.com/ProtonMail/gluon/imap"
)

type namespace struct {
	namespaces imap.Namespaces
}

func Namespace(del string) *namespace {
	return Namespaces(imap.Namespaces{Personal: []imap.Namespace{{Delimiter: del}}})
}

// Namespaces lists the namespaces as they are given: prefixes are already in the client's encoding and an empty
// delimiter is NIL.
func Namespaces(namespaces imap.Namespaces) *namespace {
	return &namespace{namespaces: namespaces}
}

func (r *namespace) Send(s Session) error {
	return s.WriteResponse(r.String())
}

func (r *namespace) String() string {
	return join([]string{
		"* NAMESPACE",
		namespaceList(r.namespaces.Personal),
		namespaceList(r.namespaces.OtherUsers),
		namespaceList(r.namespaces.Shared),
	})
}

// Namespace = nil / "(" 1*( "(" string SP (<"> QUOTED_CHAR <"> / nil) ")" ) ")"
func namespaceList(namespaces []imap.Namespace) string {
	if len(namespaces) == 0 {
		return "NIL"
	}

	var b strings.Builder

	b.WriteString("(")

	for _, namespace := range namespaces {
		del := "NIL"

		if namespace.Delimiter != "" {
			del = strconv.Quote(namespace.Delimiter)
		}

		b.WriteString("(" + imapString(namespace.Prefix) + " " + del + ")")
	}

	b.WriteString(")")

	return b.String()
}

// imapString writes the value as a quoted string, or as a literal if it holds a character a quoted string cannot.
func imapString(value string) string {
	for i := 0; i < len(value); i++ {
		if c := value[i]; c < ' ' || c == 0x7f {
			return "{" + strconv.Itoa(len(value)) + "}\r\n" + value
		}
	}

	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}
