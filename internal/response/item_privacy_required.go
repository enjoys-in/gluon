package response

type itemPrivacyRequired struct{}

// ItemPrivacyRequired is the PRIVACYREQUIRED response code (RFC 5530): the command needs an encrypted connection.
func ItemPrivacyRequired() *itemPrivacyRequired {
	return &itemPrivacyRequired{}
}

func (c *itemPrivacyRequired) String() string {
	return "PRIVACYREQUIRED"
}
