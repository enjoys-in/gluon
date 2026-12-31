package command

import (
	"fmt"
	"strings"

	"github.com/ProtonMail/gluon/rfcparser"
)

// FetchAttributeGmailLabels asks for the Gmail labels of the message (X-GM-EXT-1).
type FetchAttributeGmailLabels struct{}

func (f FetchAttributeGmailLabels) String() string {
	return "X-GM-LABELS"
}

// SearchKeyGmailLabels matches the messages that carry the given Gmail label (X-GM-EXT-1).
type SearchKeyGmailLabels struct {
	Value string
}

func (s SearchKeyGmailLabels) String() string {
	return fmt.Sprintf("X-GM-LABELS %v", s.Value)
}

func (s SearchKeyGmailLabels) SanitizedString() string {
	return fmt.Sprintf("X-GM-LABELS %v", sanitizeString(s.Value))
}

// StoreDataItem is what a STORE command changes: the flags or the Gmail labels.
type StoreDataItem int

const (
	StoreDataItemFlags StoreDataItem = iota
	StoreDataItemGmailLabels
)

// consumeGmailName consumes what follows the "X" of an X-GM-EXT-1 name, the "X" itself having been read as a keyword,
// and returns the name in upper case.
func consumeGmailName(p *rfcparser.Parser, name rfcparser.String, kind string) (string, error) {
	if err := p.ConsumeBytesFold('-', 'G', 'M', '-'); err != nil {
		return "", p.MakeErrorAtOffset(fmt.Sprintf("unknown %v '%v'", kind, name.Value), name.Offset)
	}

	rest, err := p.CollectBytesWhileMatches(rfcparser.TokenTypeChar)
	if err != nil {
		return "", err
	}

	return "X-GM-" + strings.ToUpper(string(rest.Value)), nil
}

func handleGmailFetchAttribute(p *rfcparser.Parser, name rfcparser.String) (FetchAttribute, error) {
	// fetch-att =/ "X-GM-LABELS" / "X-GM-MSGID" / "X-GM-THRID"
	gmName, err := consumeGmailName(p, name, "fetch attribute")
	if err != nil {
		return nil, err
	}

	switch gmName {
	case "X-GM-LABELS":
		return &FetchAttributeGmailLabels{}, nil
	case "X-GM-MSGID":
		return &FetchAttributeGmailMsgID{}, nil
	case "X-GM-THRID":
		return &FetchAttributeGmailThrID{}, nil
	default:
		return nil, p.MakeErrorAtOffset(fmt.Sprintf("unknown fetch attribute '%v'", gmName), name.Offset)
	}
}

func handleGmailSearchKey(p *rfcparser.Parser, name rfcparser.String) (SearchKey, error) {
	// search-key =/ "X-GM-LABELS" SP astring / "X-GM-MSGID" SP gm-id / "X-GM-THRID" SP gm-id
	gmName, err := consumeGmailName(p, name, "search key")
	if err != nil {
		return nil, err
	}

	switch gmName {
	case "X-GM-LABELS":
		value, err := parseStringKeyAString(p)
		if err != nil {
			return nil, err
		}

		return &SearchKeyGmailLabels{Value: value}, nil

	case "X-GM-MSGID":
		value, err := parseGmailID(p, gmName)
		if err != nil {
			return nil, err
		}

		return &SearchKeyGmailMsgID{Value: value}, nil

	case "X-GM-THRID":
		value, err := parseGmailID(p, gmName)
		if err != nil {
			return nil, err
		}

		return &SearchKeyGmailThrID{Value: value}, nil

	case "X-GM-RAW":
		// The argument is a Gmail search query, which Gluon cannot evaluate. It is read so that a literal is not left
		// on the wire.
		if _, err := parseStringKeyAString(p); err != nil {
			return nil, err
		}

		return nil, p.MakeErrorAtOffset("X-GM-RAW is not supported", name.Offset)

	default:
		return nil, p.MakeErrorAtOffset(fmt.Sprintf("unknown search key '%v'", gmName), name.Offset)
	}
}

func parseGmailLabelList(p *rfcparser.Parser) ([]string, error) {
	// store-att-flags =/ (["+" / "-"] "X-GM-LABELS" [".SILENT"]) SP ("(" [label *(SP label)] ")" / label)
	if ok, err := p.Matches(rfcparser.TokenTypeLParen); err != nil {
		return nil, err
	} else if !ok {
		label, err := parseGmailLabel(p)
		if err != nil {
			return nil, err
		}

		return []string{label}, nil
	}

	var labels []string

	for !p.Check(rfcparser.TokenTypeRParen) {
		if len(labels) > 0 {
			if err := p.Consume(rfcparser.TokenTypeSP, "expected space between labels"); err != nil {
				return nil, err
			}
		}

		label, err := parseGmailLabel(p)
		if err != nil {
			return nil, err
		}

		labels = append(labels, label)
	}

	if err := p.Consume(rfcparser.TokenTypeRParen, "expected ) at end of label list"); err != nil {
		return nil, err
	}

	return labels, nil
}

func parseGmailLabel(p *rfcparser.Parser) (string, error) {
	// label = astring / "\" atom
	if ok, err := p.Matches(rfcparser.TokenTypeBackslash); err != nil {
		return "", err
	} else if ok {
		atom, err := p.ParseAtom()
		if err != nil {
			return "", err
		}

		return `\` + atom, nil
	}

	label, err := p.ParseAString()
	if err != nil {
		return "", err
	}

	return label.Value, nil
}
