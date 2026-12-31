package response

import (
	"strconv"
	"strings"

	"github.com/emersion/go-imap/utf7"
)

type itemGmailLabels struct {
	labels []string
	utf8   bool
}

// ItemGmailLabels is the X-GM-LABELS fetch item (X-GM-EXT-1). Like mailbox names, the labels are sent in modified
// UTF-7, or in UTF-8 once the client has enabled UTF8=ACCEPT.
func ItemGmailLabels(labels []string) *itemGmailLabels {
	return &itemGmailLabels{labels: labels}
}

func (c *itemGmailLabels) WithUTF8(utf8 bool) *itemGmailLabels {
	c.utf8 = utf8
	return c
}

var gmailLabelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func (c *itemGmailLabels) String() string {
	labels := make([]string, 0, len(c.labels))

	for _, label := range c.labels {
		labels = append(labels, c.label(label))
	}

	return "X-GM-LABELS (" + strings.Join(labels, " ") + ")"
}

func (c *itemGmailLabels) label(label string) string {
	if !c.utf8 {
		if encoded, err := utf7.Encoding.NewEncoder().String(label); err == nil {
			label = encoded
		}
	}

	// A quoted string cannot carry control characters.
	if strings.ContainsFunc(label, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "{" + strconv.Itoa(len(label)) + "}\r\n" + label
	}

	return `"` + gmailLabelEscaper.Replace(label) + `"`
}
