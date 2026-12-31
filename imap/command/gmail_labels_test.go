package command

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParser_StoreCommandAddGmailLabels(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionAddFlags,
		Flags:    []string{"Label1", "Label2"},
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 +X-GM-LABELS ("Label1" "Label2")`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_StoreCommandRemoveGmailLabels(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionRemFlags,
		Flags:    []string{"Label1"},
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 -X-GM-LABELS ("Label1")`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

// Without + or -, the labels replace the ones the message has, as for FLAGS.
func TestParser_StoreCommandSetGmailLabels(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionSetFlags,
		Flags:    []string{"Label1"},
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 X-GM-LABELS ("Label1")`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_StoreCommandSetGmailLabelsEmpty(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionSetFlags,
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 x-gm-labels ()`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

// Python's imaplib, as used by Paperless-NGX, sends a single label without parentheses.
func TestParser_StoreCommandAddGmailLabelsBare(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionAddFlags,
		Flags:    []string{"Paperless"},
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 +X-GM-LABELS Paperless`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_StoreCommandGmailLabelsWithSpaces(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionAddFlags,
		Flags:    []string{"Label With Spaces", "Other"},
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 +X-GM-LABELS ("Label With Spaces" Other)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_StoreCommandGmailLabelsSystemLabel(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionAddFlags,
		Flags:    []string{`\Inbox`, "Work"},
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 +X-GM-LABELS (\Inbox Work)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_StoreCommandGmailLabelsLiteral(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionAddFlags,
		Flags:    []string{"R&D", "Work"},
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 +X-GM-LABELS ({3}`, `R&D Work)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_StoreCommandGmailLabelsSilent(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:   []SeqRange{{Begin: 1, End: 1}},
		Action:   StoreActionAddFlags,
		Flags:    []string{"Label1"},
		Silent:   true,
		DataItem: StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1 +X-GM-LABELS.SILENT ("Label1")`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_StoreCommandGmailLabelsUnchangedSince(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Store{
		SeqSet:         []SeqRange{{Begin: 1, End: 2}},
		Action:         StoreActionAddFlags,
		Flags:          []string{"Label1"},
		UnchangedSince: modSeqPtr(12),
		DataItem:       StoreDataItemGmailLabels,
	}}

	cmd, err := testParseCommand(`tag STORE 1:2 (UNCHANGEDSINCE 12) +X-GM-LABELS (Label1)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
	require.Equal(t, `STORE [1:2] (UNCHANGEDSINCE 12) +X-GM-LABELS [Label1]`, cmd.Payload.(*Store).String())
}

func TestParser_StoreCommandGmailLabelsInvalid(t *testing.T) {
	for _, input := range []string{
		`tag STORE 1 +X-GM-LABEL ("Label1")`,
		`tag STORE 1 +X-GM-MSGID 1`,
		`tag STORE 1 +X-GM-LABELS`,
		`tag STORE 1 +X-GM-LABELS ("Label1"`,
		`tag STORE 1 +X-GM-LABELS ("Label1""Label2")`,
		`tag STORE 1 +XFLAGS (\Seen)`,
	} {
		_, err := testParseCommand(input)
		require.Error(t, err, input)
	}
}

func TestParser_FetchCommandGmailLabels(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Fetch{
		SeqSet:     []SeqRange{{Begin: 1, End: 1}},
		Attributes: []FetchAttribute{&FetchAttributeGmailLabels{}},
	}}

	cmd, err := testParseCommand(`tag FETCH 1 X-GM-LABELS`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_FetchCommandGmailLabelsInList(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Fetch{
		SeqSet:     []SeqRange{{Begin: 1, End: 1}},
		Attributes: []FetchAttribute{&FetchAttributeFlags{}, &FetchAttributeGmailLabels{}, &FetchAttributeUID{}},
	}}

	cmd, err := testParseCommand(`tag FETCH 1 (FLAGS x-gm-labels UID)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_FetchCommandGmailLabelsChangedSince(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Fetch{
		SeqSet:       []SeqRange{{Begin: 1, End: 1}},
		Attributes:   []FetchAttribute{&FetchAttributeGmailLabels{}},
		ChangedSince: modSeqPtr(5),
	}}

	cmd, err := testParseCommand(`tag FETCH 1 X-GM-LABELS (CHANGEDSINCE 5)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)

	expected.Payload.(*Fetch).Attributes = []FetchAttribute{&FetchAttributeGmailLabels{}, &FetchAttributeModSeq{}}

	cmd, err = testParseCommand(`tag FETCH 1 (X-GM-LABELS MODSEQ) (CHANGEDSINCE 5)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_FetchCommandGmailLabelsInvalid(t *testing.T) {
	for _, input := range []string{
		`tag FETCH 1 X-GM-LABEL`,
		`tag FETCH 1 (X-GM-MSGID)`,
		`tag FETCH 1 X`,
		`tag FETCH 1 (FLAGS X-GM-)`,
	} {
		_, err := testParseCommand(input)
		require.Error(t, err, input)
	}
}

func TestParser_SearchCommandGmailLabels(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Search{
		Keys: []SearchKey{&SearchKeyGmailLabels{Value: "Paperless"}},
	}}

	cmd, err := testParseCommand(`tag SEARCH X-GM-LABELS "Paperless"`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)

	cmd, err = testParseCommand(`tag SEARCH x-gm-labels Paperless`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

// Paperless-NGX finds the messages it has not handled yet with NOT X-GM-LABELS.
func TestParser_SearchCommandNotGmailLabels(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Search{
		Keys: []SearchKey{
			&SearchKeyNot{Key: &SearchKeyGmailLabels{Value: "Paperless"}},
			&SearchKeyUnseen{},
		},
	}}

	cmd, err := testParseCommand(`tag SEARCH NOT X-GM-LABELS "Paperless" UNSEEN`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_SearchCommandGmailLabelsReturn(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Search{
		Keys:   []SearchKey{&SearchKeyGmailLabels{Value: "Work"}},
		Return: []SearchReturnOption{SearchReturnCount, SearchReturnSave},
	}}

	cmd, err := testParseCommand(`tag SEARCH RETURN (COUNT SAVE) X-GM-LABELS Work`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_SearchCommandGmailLabelsInvalid(t *testing.T) {
	for _, input := range []string{
		`tag SEARCH X-GM-LABELS`,
		`tag SEARCH X-GM-LABEL "Paperless"`,
		`tag SEARCH X-GM-RAW "has:attachment"`,
		`tag SEARCH NOT X-GM-LABELS`,
	} {
		_, err := testParseCommand(input)
		require.Error(t, err, input)
	}
}
