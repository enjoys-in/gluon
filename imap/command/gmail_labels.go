package command

import (
	"fmt"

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

// consumeGmailLabelsName consumes what follows the "X" of "X-GM-LABELS"; the "X" itself has been read as a keyword.
func consumeGmailLabelsName(p *rfcparser.Parser, name rfcparser.String, kind string) error {
	if err := p.ConsumeBytesFold('-', 'G', 'M', '-', 'L', 'A', 'B', 'E', 'L', 'S'); err != nil {
		return p.MakeErrorAtOffset(fmt.Sprintf("unknown %v '%v'", kind, name.Value), name.Offset)
	}

	return nil
}

func handleGmailLabelsFetchAttribute(p *rfcparser.Parser, name rfcparser.String) (FetchAttribute, error) {
	// fetch-att =/ "X-GM-LABELS"
	if err := consumeGmailLabelsName(p, name, "fetch attribute"); err != nil {
		return nil, err
	}

	return &FetchAttributeGmailLabels{}, nil
}

func handleGmailLabelsSearchKey(p *rfcparser.Parser, name rfcparser.String) (SearchKey, error) {
	// search-key =/ "X-GM-LABELS" SP astring
	if err := consumeGmailLabelsName(p, name, "search key"); err != nil {
		return nil, err
	}

	value, err := parseStringKeyAString(p)
	if err != nil {
		return nil, err
	}

	return &SearchKeyGmailLabels{Value: value}, nil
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
