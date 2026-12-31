package imap

import (
	"strings"

	"github.com/ProtonMail/gluon/rfc5322"
	"github.com/ProtonMail/gluon/rfc822"
	"github.com/sirupsen/logrus"
)

func Envelope(header *rfc822.Header) (string, error) {
	builder := strings.Builder{}
	writer := singleParListWriter{b: &builder}
	paramList := newParamListWithoutGroup()

	if err := envelope(header, &paramList, &writer); err != nil {
		return "", err
	}

	return builder.String(), nil
}

func envelope(header *rfc822.Header, c *paramList, writer parListWriter) error {
	fields := c.newChildList(writer)
	defer fields.finish(writer)

	fields.
		addString(writer, header.Get("Date")).
		addString(writer, header.Get("Subject"))

	// RFC 3501: an absent or empty Sender or Reply-To is set to the From value.
	from := tryParseAddressList(header.Get("From"))

	sender := tryParseAddressList(header.Get("Sender"))
	if len(sender) == 0 {
		sender = from
	}

	replyTo := tryParseAddressList(header.Get("Reply-To"))
	if len(replyTo) == 0 {
		replyTo = from
	}

	fields.
		addAddresses(writer, from).
		addAddresses(writer, sender).
		addAddresses(writer, replyTo).
		addAddresses(writer, tryParseAddressList(header.Get("To"))).
		addAddresses(writer, tryParseAddressList(header.Get("Cc"))).
		addAddresses(writer, tryParseAddressList(header.Get("Bcc")))

	fields.addString(writer, header.Get("In-Reply-To"))

	fields.addString(writer, header.Get("Message-Id"))

	return nil
}

func tryParseAddressList(val string) []*rfc5322.AddressGroup {
	addr, err := rfc5322.ParseAddressGroups(strings.TrimSpace(val))
	if err != nil {
		logrus.WithError(err).Error("Failed to parse address")
		return nil // RFC3501 empty address list should return NIL
	}

	return addr
}
