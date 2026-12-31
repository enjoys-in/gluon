package response

type itemNoPerm struct{}

// ItemNoPerm is the NOPERM response code: the access control list does not let the user do this (RFC 5530).
func ItemNoPerm() *itemNoPerm {
	return &itemNoPerm{}
}

func (c *itemNoPerm) String() string {
	return "NOPERM"
}
