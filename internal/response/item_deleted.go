package response

import "fmt"

type itemDeleted struct {
	n int
}

// ItemDeleted is the DELETED status data item, the number of messages with the \Deleted flag (RFC 9051).
func ItemDeleted(n int) *itemDeleted {
	return &itemDeleted{n: n}
}

func (s *itemDeleted) String() string {
	return fmt.Sprintf("DELETED %v", s.n)
}
