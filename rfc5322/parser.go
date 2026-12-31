package rfc5322

import (
	"net/mail"
	"time"

	"github.com/ProtonMail/gluon/rfcparser"
)

type Parser struct {
	source  *BacktrackingByteScanner
	scanner *rfcparser.Scanner
	parser  *rfcparser.Parser
}

type parserStringType int

const (
	parserStringTypeOther parserStringType = iota
	parserStringTypeUnspaced
	parserStringTypeEncoded
)

type parserString struct {
	String rfcparser.String
	Type   parserStringType
}

func ParseAddress(input string) ([]*mail.Address, error) {
	if len(input) == 0 {
		return nil, nil
	}

	source := NewBacktrackingByteScanner([]byte(input))
	scanner := rfcparser.NewScannerWithReader(source)
	parser := rfcparser.NewParser(scanner)

	p := Parser{
		source:  source,
		scanner: scanner,
		parser:  parser,
	}

	if err := p.parser.Advance(); err != nil {
		return nil, err
	}

	addr, _, err := parseAddress(&p)
	if err != nil {
		return nil, err
	}

	return toMailAddresses([]*addressListItem{addr}), nil
}

func ParseAddressList(input string) ([]*mail.Address, error) {
	if len(input) == 0 {
		return nil, nil
	}

	source := NewBacktrackingByteScanner([]byte(input))
	scanner := rfcparser.NewScannerWithReader(source)
	parser := rfcparser.NewParser(scanner)

	p := Parser{
		source:  source,
		scanner: scanner,
		parser:  parser,
	}

	if err := p.parser.Advance(); err != nil {
		return nil, err
	}

	items, err := parseAddressList(&p)
	if err != nil {
		return nil, err
	}

	return toMailAddresses(items), nil
}

// Address is a mailbox of an address list. Route is the obsolete source route (RFC 5322 obs-route) and,
// when the mailbox has no display name, Name is its trailing comment, as in "user@example.com (Real Name)".
type Address struct {
	Name    string
	Route   string
	Address string
}

// AddressGroup is a group of an address list, or a mailbox outside any group when IsGroup is false.
type AddressGroup struct {
	Name      string
	IsGroup   bool
	Addresses []*Address
}

// ParseAddressGroups parses an address list like ParseAddressList but keeps its groups.
func ParseAddressGroups(input string) ([]*AddressGroup, error) {
	if len(input) == 0 {
		return nil, nil
	}

	source := NewBacktrackingByteScanner([]byte(input))
	scanner := rfcparser.NewScannerWithReader(source)
	parser := rfcparser.NewParser(scanner)

	p := Parser{
		source:  source,
		scanner: scanner,
		parser:  parser,
	}

	if err := p.parser.Advance(); err != nil {
		return nil, err
	}

	items, err := parseAddressList(&p)
	if err != nil {
		return nil, err
	}

	return toAddressGroups(items), nil
}

func ParseDateTime(input string) (time.Time, error) {
	source := NewBacktrackingByteScanner([]byte(input))
	scanner := rfcparser.NewScannerWithReader(source)
	parser := rfcparser.NewParser(scanner)

	p := Parser{
		source:  source,
		scanner: scanner,
		parser:  parser,
	}

	if err := p.parser.Advance(); err != nil {
		return time.Time{}, err
	}

	return parseDTDateTime(p.parser)
}

type ParserState struct {
	scanner BacktrackingByteScannerScope
	parser  rfcparser.ParserState
}

func (p *Parser) SaveState() ParserState {
	scannerScope := p.source.SaveState()

	return ParserState{
		scanner: scannerScope,
		parser:  p.parser.SaveState(),
	}
}

// offset returns the input position of the current token.
func (p *Parser) offset() int {
	if p.parser.Check(rfcparser.TokenTypeEOF) {
		return len(p.source.data)
	}

	return p.source.offset - 1
}

func (p *Parser) RestoreState(s ParserState) {
	p.source.RestoreState(s.scanner)
	p.parser.RestoreState(s.parser)
}
