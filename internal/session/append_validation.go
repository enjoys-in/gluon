package session

import (
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/rfcvalidation"
)

// DisableAppendValidation lets APPEND store messages whose header fields fail the RFC 5322 checks, such as old mail
// without a Date field that is being imported.
func (s *Session) DisableAppendValidation() {
	s.appendValidationDisabled = true
}

// validateAppend checks the header fields of a message to append. A message that fails is answered with NO: RFC 3501
// section 6.3.11 lists an error in the message text as a reason for NO, BAD is for commands that do not parse.
func (s *Session) validateAppend(tag string, literal []byte) error {
	if s.appendValidationDisabled {
		return nil
	}

	if err := rfcvalidation.ValidateMessageHeaderFields(literal); err != nil {
		return response.No(tag).WithError(err)
	}

	return nil
}
