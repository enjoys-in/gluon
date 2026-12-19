package command

import (
	"strings"

	"github.com/ProtonMail/gluon/rfcparser"
)

// FetchAttributePreview asks for a short text preview of the message (RFC 8970). With Lazy the server may answer
// NIL instead of building a preview it does not have at hand.
type FetchAttributePreview struct {
	Lazy bool
}

func (f FetchAttributePreview) String() string {
	if f.Lazy {
		return "PREVIEW (LAZY)"
	}

	return "PREVIEW"
}

// parseFetchAttributeModifiers parses the modifier list that can follow a fetch attribute.
func parseFetchAttributeModifiers(p *rfcparser.Parser, attribute FetchAttribute) error {
	// fetch-att =/ "PREVIEW" [SP "(" "LAZY" ")"]
	preview, ok := attribute.(*FetchAttributePreview)
	if !ok {
		return p.MakeError("unexpected modifiers after fetch attribute")
	}

	if err := p.Consume(rfcparser.TokenTypeLParen, "expected ( for preview modifiers start"); err != nil {
		return err
	}

	offset := p.CurrentToken().Offset

	modifier, err := p.ParseAtom()
	if err != nil {
		return err
	}

	if !strings.EqualFold(modifier, "LAZY") {
		return p.MakeErrorAtOffset("unknown preview modifier '"+modifier+"'", offset)
	}

	preview.Lazy = true

	return p.Consume(rfcparser.TokenTypeRParen, "expected ) for preview modifiers end")
}

// parseLonePreviewModifiers tells "PREVIEW (LAZY)" from "PREVIEW (CHANGEDSINCE n)": both put a list after a lone attribute.
func parseLonePreviewModifiers(p *rfcparser.Parser, preview *FetchAttributePreview, fetch *Fetch) error {
	if ok, err := p.Matches(rfcparser.TokenTypeSP); err != nil || !ok {
		return err
	}

	if err := p.Consume(rfcparser.TokenTypeLParen, "expected ( for modifiers start"); err != nil {
		return err
	}

	name, err := parseFetchAttributeName(p)
	if err != nil {
		return err
	}

	if name.Value != "lazy" {
		return parseFetchModifierList(p, fetch, name)
	}

	preview.Lazy = true

	if err := p.Consume(rfcparser.TokenTypeRParen, "expected ) for preview modifiers end"); err != nil {
		return err
	}

	if ok, err := p.Matches(rfcparser.TokenTypeSP); err != nil || !ok {
		return err
	}

	return parseFetchModifiers(p, fetch)
}
