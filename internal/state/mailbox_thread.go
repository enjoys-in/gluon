package state

import (
	"context"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/ProtonMail/gluon/async"
	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/contexts"
	"github.com/ProtonMail/gluon/internal/response"
	"github.com/ProtonMail/gluon/rfc5322"
	"github.com/ProtonMail/gluon/rfc822"
	"github.com/bradenaw/juniper/parallel"
	"golang.org/x/text/encoding"
)

// threadMaxReferences bounds the references used per message and the ancestor walk done for each link, so that
// crafted References headers cannot make threading quadratic.
const threadMaxReferences = 1000

// threadMessageInfo holds information about a single message for threading.
type threadMessageInfo struct {
	messageID  string
	references []string
	subject    string
	date       int64 // the sent date in Unix seconds, or the internal date when the Date header is missing or invalid
	seq        imap.SeqID
	uid        imap.UID
}

// Thread performs the THREAD command per RFC 5256.
func (m *Mailbox) Thread(ctx context.Context, algorithm string, searchKeys []command.SearchKey, decoder *encoding.Decoder) ([]*response.ThreadNode, error) {
	// Filter messages using existing search infrastructure.
	op, err := buildSearchOpWithConnector(ctx, m, searchKeys, decoder)
	if err != nil {
		return nil, err
	}

	msgCount := m.snap.len()

	type matchedMsg struct {
		msg   snapMsgWithSeq
		match bool
	}

	matched := make([]matchedMsg, msgCount)

	activeRequests := atomic.AddInt32(&totalActiveSearchRequests, 1)
	defer atomic.AddInt32(&totalActiveSearchRequests, -1)

	var parallelismCount int

	if contexts.IsParallelismDisabledCtx(ctx) {
		parallelismCount = 1
	} else {
		parallelismCount = runtime.NumCPU() / int(activeRequests)
	}

	if parallelismCount < 1 {
		parallelismCount = 1
	}

	if err := parallel.DoContext(ctx, parallelismCount, msgCount, func(ctx context.Context, i int) error {
		defer async.HandlePanic(m.state.panicHandler)

		msg, ok := m.snap.messages.getWithSeqID(imap.SeqID(uint32(i + 1)))
		if !ok {
			return nil
		}

		matches, err := applySearch(ctx, m, msg, op)
		if err != nil {
			return err
		}

		matched[i] = matchedMsg{msg: msg, match: matches}

		return nil
	}); err != nil {
		return nil, err
	}

	// Collect matched messages.
	var matchedMsgs []snapMsgWithSeq

	for _, m := range matched {
		if m.match {
			matchedMsgs = append(matchedMsgs, m.msg)
		}
	}

	if len(matchedMsgs) == 0 {
		return nil, nil
	}

	// Extract threading info (Message-ID, References, In-Reply-To, Subject, Date).
	infos := make([]*threadMessageInfo, len(matchedMsgs))

	if err := parallel.DoContext(ctx, parallelismCount, len(matchedMsgs), func(ctx context.Context, i int) error {
		defer async.HandlePanic(m.state.panicHandler)

		msg := matchedMsgs[i]

		literal, err := m.state.getLiteral(ctx, msg.ID)
		if err != nil {
			return err
		}

		headerBytes, _ := rfc822.Split(literal)

		header, err := rfc822.NewHeader(headerBytes)
		if err != nil {
			return err
		}

		info := &threadMessageInfo{
			messageID: extractMessageID(header.Get("Message-Id")),
			subject:   header.Get("Subject"),
			seq:       msg.Seq,
			uid:       msg.UID,
		}

		// RFC 5256 section 3: the References header, or the first message-id of In-Reply-To when there is none.
		info.references = parseMessageIDList(header.Get("References"))
		if len(info.references) == 0 {
			if irt := parseMessageIDList(header.Get("In-Reply-To")); len(irt) > 0 {
				info.references = irt[:1]
			}
		} else if len(info.references) > threadMaxReferences {
			info.references = info.references[:threadMaxReferences]
		}

		// RFC 5256 section 2.2: a missing or unparsable Date is replaced by the INTERNALDATE.
		if dt, err := rfc5322.ParseDateTime(header.Get("Date")); err == nil {
			info.date = dt.Unix()
		} else if err := stateDBRead(ctx, m.state, func(ctx context.Context, client db.ReadOnly) error {
			date, _, err := client.GetMessageDateAndSize(ctx, msg.ID.InternalID)
			if err != nil {
				return err
			}

			info.date = date.Unix()

			return nil
		}); err != nil {
			return err
		}

		infos[i] = info

		return nil
	}); err != nil {
		return nil, err
	}

	if algorithm == "ORDEREDSUBJECT" {
		return threadByOrderedSubject(infos, contexts.IsUID(ctx)), nil
	}

	return threadByReferences(infos, contexts.IsUID(ctx)), nil
}

// threadByOrderedSubject implements the ORDEREDSUBJECT algorithm of RFC 5256 section 3: the messages are sorted by
// base subject and sent date, each run of one base subject is a thread whose first message is the parent of the
// others, and the threads are sorted by the sent date of their first message.
func threadByOrderedSubject(infos []*threadMessageInfo, useUID bool) []*response.ThreadNode {
	type subjectInfo struct {
		info *threadMessageInfo
		base string
	}

	sorted := make([]subjectInfo, 0, len(infos))

	for _, info := range infos {
		if info != nil {
			sorted = append(sorted, subjectInfo{info: info, base: extractBaseSubject(info.subject)})
		}
	}

	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].base != sorted[j].base {
			return sorted[i].base < sorted[j].base
		}

		return threadInfoLess(sorted[i].info, sorted[j].info)
	})

	var (
		roots []*response.ThreadNode
		first []*threadMessageInfo
	)

	for i, s := range sorted {
		if i > 0 && s.base == sorted[i-1].base {
			root := roots[len(roots)-1]
			root.Children = append(root.Children, &response.ThreadNode{Num: getNum(s.info, useUID)})

			continue
		}

		roots = append(roots, &response.ThreadNode{Num: getNum(s.info, useUID)})
		first = append(first, s.info)
	}

	order := make([]int, len(roots))
	for i := range order {
		order[i] = i
	}

	sort.Slice(order, func(i, j int) bool {
		return threadInfoLess(first[order[i]], first[order[j]])
	})

	result := make([]*response.ThreadNode, len(roots))
	for i, idx := range order {
		result[i] = roots[idx]
	}

	return result
}

func threadInfoLess(a, b *threadMessageInfo) bool {
	if a.date != b.date {
		return a.date < b.date
	}

	return a.seq < b.seq
}

func getNum(info *threadMessageInfo, useUID bool) uint32 {
	if useUID {
		return uint32(info.uid)
	}

	return uint32(info.seq)
}

// threadNode is a container of the REFERENCES algorithm: a message, or a dummy when info is nil. Indexes point into
// threadTree.nodes; -1 is none.
type threadNode struct {
	info   *threadMessageInfo
	parent int

	// The tree without dummies (RFC 5256 section 3 step 3): each message hangs below its nearest message ancestor,
	// or below its root when every ancestor is a dummy.
	firstChild, nextSibling int
}

type threadRoot struct {
	idx            int
	dummy, ignore  bool
	replyOrForward bool
	date           int64
	seq            imap.SeqID
	subjectParent  int // the root this one is gathered with in step 5, as index+1; 0 is none
}

type threadTree struct {
	nodes []threadNode
	ids   map[string]int
}

func (t *threadTree) newNode() int {
	t.nodes = append(t.nodes, threadNode{parent: -1, firstChild: -1, nextSibling: -1})

	return len(t.nodes) - 1
}

func (t *threadTree) lookup(id string) int {
	if idx, ok := t.ids[id]; ok {
		return idx
	}

	idx := t.newNode()
	t.ids[id] = idx

	return idx
}

// link makes parent the parent of child, unless child already has a parent or the link would make a loop.
func (t *threadTree) link(parent, child int) {
	for n, depth := parent, 0; n >= 0; n, depth = t.nodes[n].parent, depth+1 {
		if n == child || depth > threadMaxReferences {
			return
		}
	}

	if t.nodes[child].parent < 0 {
		t.nodes[child].parent = parent
	}
}

// add is step 1 of the REFERENCES algorithm. A message whose Message-ID is missing or was seen on an earlier message
// gets a container of its own.
func (t *threadTree) add(info *threadMessageInfo) {
	idx := -1

	if info.messageID != "" {
		if existing := t.lookup(info.messageID); t.nodes[existing].info == nil {
			idx = existing
		}
	}

	if idx < 0 {
		idx = t.newNode()
	}

	t.nodes[idx].info = info

	parent := -1

	for i, ref := range info.references {
		refIdx := t.lookup(ref)

		if i > 0 {
			t.link(parent, refIdx)
		}

		parent = refIdx
	}

	if p := t.nodes[idx].parent; p >= 0 && p != parent {
		t.nodes[idx].parent = -1
	}

	if parent >= 0 {
		t.link(parent, idx)
	}
}

func (t *threadTree) addChild(parent, child int) {
	t.nodes[child].nextSibling = t.nodes[parent].firstChild
	t.nodes[parent].firstChild = child
}

// sortedChildren returns the children of a node by sent date, then by sequence number (step 4).
func (t *threadTree) sortedChildren(idx int) []int {
	var children []int

	for c := t.nodes[idx].firstChild; c >= 0; c = t.nodes[c].nextSibling {
		children = append(children, c)
	}

	sort.Slice(children, func(i, j int) bool {
		return threadInfoLess(t.nodes[children[i]].info, t.nodes[children[j]].info)
	})

	return children
}

// collectRoots makes the root set (step 2) and the tree without dummies (step 3), with dummy roots kept for now.
func (t *threadTree) collectRoots() []threadRoot {
	var roots []threadRoot

	// attach[i] is where the children of dummy i go: its nearest message ancestor, or its root.
	attach := make([]int, len(t.nodes))
	for i := range attach {
		attach[i] = -1
	}

	var chain []int

	attachTo := func(idx int) int {
		chain = chain[:0]

		for t.nodes[idx].info == nil && t.nodes[idx].parent >= 0 && attach[idx] < 0 {
			chain = append(chain, idx)
			idx = t.nodes[idx].parent
		}

		if attach[idx] >= 0 {
			idx = attach[idx]
		}

		for _, c := range chain {
			attach[c] = idx
		}

		return idx
	}

	for idx := range t.nodes {
		node := &t.nodes[idx]

		if node.parent < 0 {
			roots = append(roots, threadRoot{idx: idx, dummy: node.info == nil})
		} else if node.info != nil {
			t.addChild(attachTo(node.parent), idx)
		}
	}

	return roots
}

// sortRoots promotes the only child of a dummy root and sorts the roots by the sent date of their message, or of the
// first child of a dummy root.
func (t *threadTree) sortRoots(roots []threadRoot) {
	for i := range roots {
		r := &roots[i]

		if r.ignore {
			continue
		}

		if r.dummy {
			children := t.sortedChildren(r.idx)

			switch len(children) {
			case 0:
				r.ignore = true

				continue

			case 1:
				r.idx, r.dummy = children[0], false

			default:
				r.date, r.seq = t.nodes[children[0]].info.date, t.nodes[children[0]].info.seq

				continue
			}
		}

		r.date, r.seq = t.nodes[r.idx].info.date, t.nodes[r.idx].info.seq
	}

	sort.SliceStable(roots, func(i, j int) bool {
		if roots[i].date != roots[j].date {
			return roots[i].date < roots[j].date
		}

		return roots[i].seq < roots[j].seq
	})
}

// gatherSubjects is step 5 B: it finds, for each root, the root its thread is merged with.
func (t *threadTree) gatherSubjects(roots []threadRoot) {
	table := make(map[string]int)

	for i := range roots {
		r := &roots[i]

		if r.ignore {
			continue
		}

		idx := r.idx
		if r.dummy {
			idx = t.sortedChildren(r.idx)[0]
		}

		base, replyOrForward := baseSubject(t.nodes[idx].info.subject)
		if base == "" {
			continue
		}

		if j, ok := table[base]; !ok {
			table[base] = i
		} else if h := &roots[j]; !h.dummy && (r.dummy || (h.replyOrForward && !replyOrForward)) {
			h.subjectParent = i + 1
			table[base] = i
		} else {
			r.subjectParent = j + 1
		}

		r.replyOrForward = replyOrForward
	}
}

// mergeSubjects is step 5 C. It reports whether any thread was merged.
func (t *threadTree) mergeSubjects(roots []threadRoot) ([]threadRoot, bool) {
	changed := false

	for i, count := 0, len(roots); i < count; i++ {
		if roots[i].subjectParent == 0 || roots[i].ignore {
			continue
		}

		changed = true

		top := i
		for {
			top = roots[top].subjectParent - 1
			if roots[top].subjectParent == 0 {
				break
			}
		}

		cur := &roots[i]

		switch {
		case cur.dummy:
			for c := t.nodes[cur.idx].firstChild; c >= 0; {
				next := t.nodes[c].nextSibling
				t.addChild(roots[top].idx, c)
				c = next
			}

			t.nodes[cur.idx].firstChild = -1
			cur.ignore = true

		case roots[top].dummy || (cur.replyOrForward && !roots[top].replyOrForward):
			t.addChild(roots[top].idx, cur.idx)
			cur.ignore = true

		default:
			dummy := t.newNode()
			t.addChild(dummy, roots[top].idx)
			t.addChild(dummy, cur.idx)

			roots[top].subjectParent = len(roots) + 1
			roots[top].ignore = true
			cur.ignore = true

			roots = append(roots, threadRoot{idx: dummy, dummy: true})
		}
	}

	return roots, changed
}

func (t *threadTree) toThreadNode(idx int, useUID bool) *response.ThreadNode {
	node := &response.ThreadNode{}

	if info := t.nodes[idx].info; info != nil {
		node.Num = getNum(info, useUID)
	}

	for _, c := range t.sortedChildren(idx) {
		node.Children = append(node.Children, t.toThreadNode(c, useUID))
	}

	return node
}

// threadByReferences implements the REFERENCES threading algorithm of RFC 5256 section 3.
func threadByReferences(infos []*threadMessageInfo, useUID bool) []*response.ThreadNode {
	t := &threadTree{ids: make(map[string]int)}

	for _, info := range infos {
		if info != nil {
			t.add(info)
		}
	}

	roots := t.collectRoots()

	t.sortRoots(roots)
	t.gatherSubjects(roots)

	roots, changed := t.mergeSubjects(roots)
	if changed {
		t.sortRoots(roots)
	}

	var nodes []*response.ThreadNode

	for _, r := range roots {
		if !r.ignore {
			nodes = append(nodes, t.toThreadNode(r.idx, useUID))
		}
	}

	return nodes
}

var messageIDPattern = regexp.MustCompile(`<([^>]+)>`)

func extractMessageID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	matches := messageIDPattern.FindStringSubmatch(value)
	if len(matches) >= 2 {
		return matches[1]
	}

	return value
}

func parseMessageIDList(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	matches := messageIDPattern.FindAllStringSubmatch(value, -1)

	var result []string

	for _, m := range matches {
		if len(m) >= 2 {
			result = append(result, m[1])
		}
	}

	return result
}
