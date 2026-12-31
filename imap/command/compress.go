package command

import (
	"fmt"

	"github.com/ProtonMail/gluon/rfcparser"
)

// Compress is the COMPRESS command (RFC 4978).
type Compress struct {
	Mechanism string
}

func (c Compress) String() string {
	return fmt.Sprintf("COMPRESS %v", c.Mechanism)
}

func (c Compress) SanitizedString() string {
	return c.String()
}

type CompressCommandParser struct{}

func (CompressCommandParser) FromParser(p *rfcparser.Parser) (Payload, error) {
	// compress        = "COMPRESS" SP algorithm
	// algorithm       = "DEFLATE"
	if err := p.Consume(rfcparser.TokenTypeSP, "expected space after command"); err != nil {
		return nil, err
	}

	mechanism, err := p.ParseAtom()
	if err != nil {
		return nil, err
	}

	return &Compress{Mechanism: mechanism}, nil
}
