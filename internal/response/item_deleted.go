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

type itemDeletedStorage struct {
	n int
}

// ItemDeletedStorage is the DELETED-STORAGE status data item, the space EXPUNGE would free in units of 1024 octets
// (RFC 9208).
func ItemDeletedStorage(n int) *itemDeletedStorage {
	return &itemDeletedStorage{n: n}
}

func (s *itemDeletedStorage) String() string {
	return fmt.Sprintf("DELETED-STORAGE %v", s.n)
}
