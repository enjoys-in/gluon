package response

import (
	"fmt"
	"strconv"

	"github.com/ProtonMail/gluon/imap"
	"github.com/bradenaw/juniper/xslices"
)

type list struct {
	name, del string
	att       imap.FlagSet
	childInfo []string
	oldName   string
	xlist     bool
}

func List() *list {
	return &list{att: imap.NewFlagSet()}
}

func (r *list) WithName(name string) *list {
	r.name = name
	return r
}

// WithXList makes it an XLIST response (Gmail).
func (r *list) WithXList() *list {
	r.xlist = true
	return r
}

func (r *list) WithDelimiter(del string) *list {
	r.del = del
	return r
}

func (r *list) WithAttributes(att imap.FlagSet) *list {
	r.att.AddFlagSetToSelf(att)
	return r
}

func (r *list) WithChildInfo(childInfo []string) *list {
	r.childInfo = childInfo
	return r
}

// WithOldName adds the OLDNAME extended data item of a renamed mailbox (RFC 5465 section 5.4).
func (r *list) WithOldName(name string) *list {
	r.oldName = name
	return r
}

func (r *list) Send(s Session) error {
	return s.WriteResponse(r.String())
}

func (r *list) String() string {
	del := "NIL"

	if r.del != "" {
		del = strconv.Quote(r.del)
	}

	keyword := "LIST"
	if r.xlist {
		keyword = "XLIST"
	}

	res := fmt.Sprintf(`* %v (%v) %v %v`, keyword, join(r.att.ToSlice()), del, strconv.Quote(r.name))

	var extended []string

	if len(r.childInfo) > 0 {
		extended = append(extended, fmt.Sprintf(`"CHILDINFO" (%v)`, join(xslices.Map(r.childInfo, strconv.Quote))))
	}

	if r.oldName != "" {
		extended = append(extended, fmt.Sprintf(`"OLDNAME" (%v)`, strconv.Quote(r.oldName)))
	}

	if len(extended) > 0 {
		res += " (" + join(extended) + ")"
	}

	return res
}
