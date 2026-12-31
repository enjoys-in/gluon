package rfc822

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"mime/quotedprintable"
	"strings"

	"github.com/sirupsen/logrus"
)

var ErrNoSuchPart = errors.New("no such parts exists")

type Section struct {
	identifier   []int
	literal      []byte
	parsedHeader *Header
	header       int
	body         int
	end          int
	children     []*Section
	digestPart   bool
}

func Parse(literal []byte) *Section {
	literalCopy := make([]byte, len(literal))
	copy(literalCopy, literal)
	return parse(literalCopy, []int{}, 0, len(literal))
}

// ParseNoAlloc parses the literal without copying it. The returned
// Section (and anything derived from it, e.g. Header()/Body()/ParseHeader())
// references the original slice; callers must not mutate it, and must not
// call mutating Header methods such as Del on the parsed header.
func ParseNoAlloc(literal []byte) *Section {
	return parse(literal, []int{}, 0, len(literal))
}

func (section *Section) Identifier() []int {
	return section.identifier
}

func (section *Section) ContentType() (MIMEType, map[string]string, error) {
	header, err := section.ParseHeader()
	if err != nil {
		return "", nil, err
	}

	contentType := header.Get("Content-Type")

	// RFC 2046 section 5.1.5: the default type of a part of a multipart/digest is message/rfc822.
	if contentType == "" && section.digestPart {
		contentType = string(MessageRFC822)
	}

	mimeType, values, err := ParseMIMEType(contentType)
	if err != nil {
		logrus.Warnf("Message contains invalid mime type: %v", contentType)

		return "", nil, nil //nolint:nilerr
	}

	return mimeType, values, nil
}

func (section *Section) Header() []byte {
	return section.literal[section.header:section.body]
}

func (section *Section) ParseHeader() (*Header, error) {
	if section.parsedHeader == nil {
		h, err := NewHeader(section.Header())
		if err != nil {
			return nil, err
		}

		section.parsedHeader = h
	}

	return section.parsedHeader, nil
}

func (section *Section) Body() []byte {
	return section.literal[section.body:section.end]
}

func (section *Section) DecodedBody() ([]byte, error) {
	header, err := section.ParseHeader()
	if err != nil {
		return nil, err
	}

	switch strings.ToLower(strings.TrimSpace(header.Get("Content-Transfer-Encoding"))) {
	case "base64":
		return base64Decode(section.Body())

	case "quoted-printable":
		return quotedPrintableDecode(section.Body())

	default:
		return section.Body(), nil
	}
}

func (section *Section) Literal() []byte {
	return section.literal[section.header:section.end]
}

func (section *Section) Children() ([]*Section, error) {
	if len(section.children) == 0 {
		if err := section.load(); err != nil {
			return nil, err
		}
	}

	return section.children, nil
}

// Part returns the body part of the message with the given part number (RFC 3501 section 6.4.5). The body of a
// message that is not multipart is its part 1.
func (section *Section) Part(identifier ...int) (*Section, error) {
	if len(identifier) == 0 {
		return section, nil
	}

	contentType, _, err := section.ContentType()
	if err != nil {
		return nil, err
	}

	if contentType.IsMultiPart() {
		return section.childPart(identifier...)
	}

	if identifier[0] != 1 {
		return nil, ErrNoSuchPart
	}

	return section.subPart(identifier[1:]...)
}

// subPart returns the part with the given part number inside the body part: a part of a multipart, or a part of
// the message held by a message/rfc822.
func (section *Section) subPart(identifier ...int) (*Section, error) {
	if len(identifier) == 0 {
		return section, nil
	}

	contentType, _, err := section.ContentType()
	if err != nil {
		return nil, err
	}

	switch {
	case contentType.IsMultiPart():
		return section.childPart(identifier...)

	case contentType == MessageRFC822:
		return parse(section.literal, section.identifier, section.body, section.end).Part(identifier...)

	default:
		return nil, ErrNoSuchPart
	}
}

func (section *Section) childPart(identifier ...int) (*Section, error) {
	children, err := section.Children()
	if err != nil {
		return nil, err
	}

	if identifier[0] <= 0 || identifier[0] > len(children) {
		return nil, ErrNoSuchPart
	}

	return children[identifier[0]-1].subPart(identifier[1:]...)
}

func (section *Section) Walk(f func(*Section) error) error {
	if err := f(section); err != nil {
		return err
	}

	children, err := section.Children()
	if err != nil {
		return err
	}

	for _, child := range children {
		if err := child.Walk(f); err != nil {
			return err
		}
	}

	return nil
}

func (section *Section) load() error {
	contentType, contentParams, err := section.ContentType()
	if err != nil {
		return err
	}

	if MIMEType(contentType) == MessageRFC822 {
		child := parse(
			section.literal[section.body:section.end],
			section.identifier,
			0,
			section.end-section.body,
		)

		if err := child.load(); err != nil {
			return err
		}

		section.children = append(section.children, child.children...)
	} else if contentType.IsMultiPart() {
		scanner, err := NewByteScanner(section.literal[section.body:section.end], []byte(contentParams["boundary"]))
		if err != nil {
			return err
		}

		res := scanner.ScanAll()

		for idx, res := range res {
			child := parse(
				section.literal,
				append(section.identifier, idx+1),
				section.body+res.Offset,
				section.body+res.Offset+len(res.Data),
			)

			child.digestPart = contentType == "multipart/digest"

			section.children = append(section.children, child)
		}
	}

	return nil
}

func Split(b []byte) ([]byte, []byte) {
	remaining := b
	splitIndex := int(0)
	separator := []byte{'\n'}

	for len(remaining) != 0 {
		index := bytes.Index(remaining, separator)
		if index < 0 {
			splitIndex += len(remaining)
			break
		}

		splitIndex += index + 1

		if len(bytes.Trim(remaining[0:index], "\r\n")) == 0 {
			break
		}

		remaining = remaining[index+1:]
	}

	return b[0:splitIndex], b[splitIndex:]
}

func parse(literal []byte, identifier []int, begin, end int) *Section {
	header, _ := Split(literal[begin:end])

	parsedHeader, err := NewHeader(header)
	if err != nil {
		header = nil
		parsedHeader = nil
	}

	return &Section{
		identifier:   identifier,
		literal:      literal,
		parsedHeader: parsedHeader,
		header:       begin,
		body:         begin + len(header),
		end:          end,
	}
}

// base64Decode follows RFC 2045 section 6.8: characters outside the base64 alphabet are ignored, and the data ends
// at the first "=". Missing padding is tolerated.
func base64Decode(b []byte) ([]byte, error) {
	data := make([]byte, 0, len(b))

	for _, c := range b {
		if c == '=' {
			break
		}

		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '+' || c == '/' {
			data = append(data, c)
		}
	}

	if len(data)%4 == 1 {
		data = data[:len(data)-1]
	}

	res := make([]byte, base64.RawStdEncoding.DecodedLen(len(data)))

	n, err := base64.RawStdEncoding.Decode(res, data)
	if err != nil {
		return nil, err
	}

	return res[0:n], nil
}

func quotedPrintableDecode(b []byte) ([]byte, error) {
	return io.ReadAll(quotedprintable.NewReader(bytes.NewReader(b)))
}
