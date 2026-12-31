package response

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestItemGmailLabelsEmpty(t *testing.T) {
	assert.Equal(t, "X-GM-LABELS ()", ItemGmailLabels(nil).String())
	assert.Equal(t, "X-GM-LABELS ()", ItemGmailLabels([]string{}).WithUTF8(true).String())
}

func TestItemGmailLabels(t *testing.T) {
	assert.Equal(t, `X-GM-LABELS ("Paperless")`, ItemGmailLabels([]string{"Paperless"}).String())
	assert.Equal(t, `X-GM-LABELS ("Label1" "Label With Spaces")`, ItemGmailLabels([]string{"Label1", "Label With Spaces"}).String())
}

// A label with a quote or a backslash stays a valid quoted string.
func TestItemGmailLabelsQuoting(t *testing.T) {
	assert.Equal(t, `X-GM-LABELS ("a\"b" "\\Inbox")`, ItemGmailLabels([]string{`a"b`, `\Inbox`}).String())
}

// Labels go out in modified UTF-7, like mailbox names and like Gmail itself.
func TestItemGmailLabelsModifiedUTF7(t *testing.T) {
	for label, want := range map[string]string{
		"Büro":           `"B&APw-ro"`,
		"R&D":            `"R&-D"`,
		"non\u00a0space": `"non&AKA-space"`,
		"tab\tstop":      `"tab&AAk-stop"`,
		"👩\u200d💻":       `"&2D3caSAN2D3cuw-"`,
	} {
		assert.Equal(t, "X-GM-LABELS ("+want+")", ItemGmailLabels([]string{label}).String(), "label %q", label)
	}
}

// After ENABLE UTF8=ACCEPT, labels go out in UTF-8 like mailbox names; one that a quoted string cannot carry is sent
// as a literal.
func TestItemGmailLabelsUTF8(t *testing.T) {
	assert.Equal(t, `X-GM-LABELS ("Büro" "R&D")`, ItemGmailLabels([]string{"Büro", "R&D"}).WithUTF8(true).String())
	assert.Equal(t, "X-GM-LABELS ({8}\r\ntab\tstop)", ItemGmailLabels([]string{"tab\tstop"}).WithUTF8(true).String())
	assert.NotEqual(t, `X-GM-LABELS ("Büro")`, ItemGmailLabels([]string{"Büro"}).String())
}
