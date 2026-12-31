package command

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParser_FetchCommandGmailIDs(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Fetch{
		SeqSet:     []SeqRange{{Begin: 1, End: SeqNumValueAsterisk}},
		Attributes: []FetchAttribute{&FetchAttributeGmailMsgID{}, &FetchAttributeGmailThrID{}},
	}}

	cmd, err := testParseCommand(`tag FETCH 1:* (X-GM-MSGID X-GM-THRID)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)

	cmd, err = testParseCommand(`tag FETCH 1:* (x-gm-msgid X-Gm-ThrId)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_FetchCommandGmailIDsWithLabels(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Fetch{
		SeqSet:       []SeqRange{{Begin: 1, End: 1}},
		Attributes:   []FetchAttribute{&FetchAttributeUID{}, &FetchAttributeGmailThrID{}, &FetchAttributeGmailLabels{}, &FetchAttributeGmailMsgID{}},
		ChangedSince: modSeqPtr(5),
	}}

	cmd, err := testParseCommand(`tag FETCH 1 (UID X-GM-THRID X-GM-LABELS X-GM-MSGID) (CHANGEDSINCE 5)`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_FetchCommandGmailIDsInvalid(t *testing.T) {
	for _, input := range []string{
		`tag FETCH 1 X-GM-MSGIDS`,
		`tag FETCH 1 X-GM-THREAD`,
		`tag FETCH 1 (X-GM-MSGID 5)`,
		`tag FETCH 1 X-GM-`,
	} {
		_, err := testParseCommand(input)
		require.Error(t, err, input)
	}
}

func TestParser_SearchCommandGmailIDs(t *testing.T) {
	expected := Command{Tag: "tag", Payload: &Search{
		Keys: []SearchKey{
			&SearchKeyGmailMsgID{Value: 1278455344230334865},
			&SearchKeyNot{Key: &SearchKeyGmailThrID{Value: 18446744073709551615}},
			&SearchKeyOr{Key1: &SearchKeyGmailThrID{Value: 0}, Key2: &SearchKeyGmailMsgID{Value: 7}},
		},
	}}

	cmd, err := testParseCommand(`tag SEARCH X-GM-MSGID 1278455344230334865 NOT X-GM-THRID 18446744073709551615 OR x-gm-thrid 0 X-GM-MSGID 7`)
	require.NoError(t, err)
	require.Equal(t, expected, cmd)
}

func TestParser_SearchCommandGmailIDsInvalid(t *testing.T) {
	for _, input := range []string{
		`tag SEARCH X-GM-MSGID`,
		`tag SEARCH X-GM-MSGID abc`,
		`tag SEARCH X-GM-MSGID -1`,
		`tag SEARCH X-GM-MSGID "12"`,
		`tag SEARCH X-GM-THRID 18446744073709551616`,
		`tag SEARCH X-GM-THRID 99999999999999999999`,
		`tag SEARCH X-GM-MSGIDS 1`,
		`tag SEARCH NOT X-GM-THRID`,
	} {
		_, err := testParseCommand(input)
		require.Error(t, err, input)
	}
}

// X-GM-RAW takes a Gmail search query, which Gluon cannot evaluate: the command is rejected once its argument, a
// literal included, has been read.
func TestParser_SearchCommandGmailRawNotSupported(t *testing.T) {
	for _, input := range []string{
		`tag SEARCH X-GM-RAW "has:attachment in:unread"`,
		`tag SEARCH X-GM-RAW has:attachment`,
		`tag SEARCH UNSEEN X-GM-RAW {4+}` + "\r\n" + `test`,
	} {
		_, err := testParseCommand(input)
		require.ErrorContains(t, err, "X-GM-RAW is not supported", input)
	}

	_, err := testParseCommand(`tag SEARCH X-GM-RAW`)
	require.Error(t, err)
}
