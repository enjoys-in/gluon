package response

type itemCode string

func (c itemCode) String() string {
	return string(c)
}

// ItemAlreadyExists is the ALREADYEXISTS response code (RFC 5530).
func ItemAlreadyExists() Item {
	return itemCode("ALREADYEXISTS")
}

// ItemNonExistent is the NONEXISTENT response code (RFC 5530).
func ItemNonExistent() Item {
	return itemCode("NONEXISTENT")
}

// ItemCannot is the CANNOT response code (RFC 5530).
func ItemCannot() Item {
	return itemCode("CANNOT")
}
