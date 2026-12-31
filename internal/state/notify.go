package state

import (
	"context"
	"slices"
	"strings"

	"github.com/ProtonMail/gluon/db"
	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/imap/command"
	"github.com/ProtonMail/gluon/internal/response"
)

// NotifyEvent is a set of the events of the NOTIFY extension (RFC 5465 section 5).
type NotifyEvent uint8

const (
	NotifyMessageNew NotifyEvent = 1 << iota
	NotifyMessageExpunge
	NotifyFlagChange
	NotifyMailboxName
	NotifySubscriptionChange
	NotifyMailboxMetadataChange
	NotifyServerMetadataChange
)

// NotifyMessageEvents are the events about messages, the only ones the SELECTED and SELECTED-DELAYED filters take.
const NotifyMessageEvents = NotifyMessageNew | NotifyMessageExpunge | NotifyFlagChange

// NotifyFilterKind is a mailbox filter of NOTIFY SET other than SELECTED and SELECTED-DELAYED. INBOXES is PERSONAL, as
// the server does not know which mailboxes messages are delivered to (RFC 5465 section 6.3).
type NotifyFilterKind int

const (
	NotifyPersonal NotifyFilterKind = iota
	NotifySubscribed
	NotifySubtree
	NotifyMailboxes
)

type NotifyFilter struct {
	Kind      NotifyFilterKind
	Mailboxes []string
	Events    NotifyEvent
}

// NotifySettings are what a NOTIFY SET command asks for. Mailbox names are UTF-8. NotPersonal are the prefixes of the
// namespaces of other users and shared mailboxes. Limit is the most changes kept between two deliveries.
type NotifySettings struct {
	Selected        NotifyEvent
	SelectedDelayed bool
	FetchAttributes []command.FetchAttribute
	Filters         []NotifyFilter
	NotPersonal     []string
	Limit           int
}

// NotifyMailbox is a watched mailbox: its status and the events asked for it, or NoAccess if the user may list it but
// not read it.
type NotifyMailbox struct {
	Name     string
	Status   MailboxStatus
	Events   NotifyEvent
	NoAccess bool
}

type NotifyList struct {
	Name       string
	OldName    string
	Delimiter  string
	Attributes imap.FlagSet
}

type NotifyMetadata struct {
	Mailbox string
	Entries []string
}

// NotifyChanges are the changes of mailboxes other than the selected one to tell the client about. Overflow means
// there were too many: NOTIFY is off now.
type NotifyChanges struct {
	Overflow bool
	Lists    []NotifyList
	Statuses []NotifyMailbox
	Metadata []NotifyMetadata
}

type notifyMailbox struct {
	name     string
	events   NotifyEvent
	noAccess bool
}

type notifyMailboxEventKind int

const (
	notifyMailboxCreated notifyMailboxEventKind = iota
	notifyMailboxDeleted
	notifyMailboxRenamed
	notifyMailboxSubscription
)

type notifyMailboxEvent struct {
	kind    notifyMailboxEventKind
	id      imap.InternalMailboxID
	name    string
	oldName string
}

type notifyState struct {
	settings   *NotifySettings
	userEvents NotifyEvent

	// watch holds the mailboxes a filter other than SELECTED matches, stale once the mailbox list may have changed.
	watch map[imap.InternalMailboxID]notifyMailbox
	stale bool

	dirty       map[imap.InternalMailboxID]NotifyEvent
	events      []notifyMailboxEvent
	metadata    []NotifyMetadata
	newMessages []imap.InternalMessageID
	overflow    bool
}

// notifyMailboxStateUpdate tells the states that NOTIFY watches mailboxes with that a mailbox was created, renamed or
// subscribed. It is not queued on the other states.
type notifyMailboxStateUpdate struct {
	event notifyMailboxEvent
}

func NewNotifyMailboxCreatedStateUpdate(name string) Update {
	return &notifyMailboxStateUpdate{event: notifyMailboxEvent{kind: notifyMailboxCreated, name: name}}
}

func NewNotifyMailboxRenamedStateUpdate(oldName, newName string) Update {
	return &notifyMailboxStateUpdate{event: notifyMailboxEvent{kind: notifyMailboxRenamed, name: newName, oldName: oldName}}
}

func NewNotifyMailboxSubscriptionStateUpdate(name string) Update {
	return &notifyMailboxStateUpdate{event: notifyMailboxEvent{kind: notifyMailboxSubscription, name: name}}
}

func (*notifyMailboxStateUpdate) Filter(*State) bool {
	return false
}

func (*notifyMailboxStateUpdate) Apply(context.Context, db.Transaction, *State) error {
	return nil
}

func (u *notifyMailboxStateUpdate) String() string {
	return "NotifyMailboxStateUpdate: " + u.event.name
}

type notifyMetadataStateUpdate struct {
	metadata NotifyMetadata
}

func (*notifyMetadataStateUpdate) Filter(*State) bool {
	return false
}

func (*notifyMetadataStateUpdate) Apply(context.Context, db.Transaction, *State) error {
	return nil
}

func (u *notifyMetadataStateUpdate) String() string {
	return "NotifyMetadataStateUpdate: " + u.metadata.Mailbox
}

// WithoutNotifyUpdates returns the updates without those only states with NOTIFY need.
func WithoutNotifyUpdates(updates []Update) []Update {
	isNotify := func(update Update) bool {
		switch update.(type) {
		case *notifyMailboxStateUpdate, *notifyMetadataStateUpdate:
			return true
		}

		return false
	}

	if !slices.ContainsFunc(updates, isNotify) {
		return updates
	}

	return slices.DeleteFunc(slices.Clone(updates), isNotify)
}

// WantsNotifyUpdates reports whether the client set NOTIFY. It can be called from any goroutine.
func (state *State) WantsNotifyUpdates() bool {
	return state.notifyOn.Load()
}

func (state *State) NotifyActive() bool {
	return state.notify != nil
}

// SetNotify replaces what NOTIFY asks for, nil for NOTIFY NONE. It returns the watched mailboxes the user may list but
// not read and, if withStatus is set, the status of those other than the selected one that message events are asked
// for, sorted by name.
func (state *State) SetNotify(ctx context.Context, settings *NotifySettings, withStatus bool) ([]NotifyMailbox, error) {
	if settings == nil {
		state.notify = nil
		state.notifyOn.Store(false)

		return nil, nil
	}

	n := &notifyState{settings: settings, dirty: make(map[imap.InternalMailboxID]NotifyEvent)}

	for _, filter := range settings.Filters {
		n.userEvents |= filter.Events & NotifyServerMetadataChange
	}

	watch, err := state.notifyWatch(ctx, settings)
	if err != nil {
		return nil, err
	}

	n.watch = watch

	state.notify = n
	state.notifyOn.Store(true)

	var res []NotifyMailbox

	if err := stateDBRead(ctx, state, func(ctx context.Context, client db.ReadOnly) error {
		for id, mbox := range watch {
			switch {
			case mbox.noAccess:
				res = append(res, NotifyMailbox{Name: mbox.name, NoAccess: true})

			case withStatus && mbox.events&NotifyMessageEvents != 0 && !state.isSelected(id):
				status, err := state.notifyStatus(ctx, client, id)
				if err != nil {
					return err
				}

				res = append(res, NotifyMailbox{Name: mbox.name, Status: status, Events: mbox.events})
			}
		}

		return nil
	}); err != nil {
		return nil, err
	}

	slices.SortFunc(res, func(a, b NotifyMailbox) int { return strings.Compare(a.Name, b.Name) })

	return res, nil
}

// NotifyMailboxesChanged makes NOTIFY read the mailbox list again before it next reports a change, after the client
// changed it itself.
func (state *State) NotifyMailboxesChanged() {
	if state.notify != nil {
		state.notify.stale = true
	}
}

// NotifyFlushSelected returns the pending responses of the selected mailbox that NOTIFY asks for right away.
func (state *State) NotifyFlushSelected(ctx context.Context) ([]response.Response, error) {
	n := state.notify
	if n == nil || state.snap == nil || n.settings.Selected == 0 || len(state.res) == 0 {
		return nil, nil
	}

	state.holdFetch = n.settings.Selected&NotifyFlagChange == 0
	defer func() { state.holdFetch = false }()

	return state.flushResponses(ctx, !n.settings.SelectedDelayed)
}

// NotifyNewMessages returns the UIDs of the messages that others added to the selected mailbox since the last call,
// with the attributes MessageNew asks the server to fetch for them.
func (state *State) NotifyNewMessages() ([]imap.UID, []command.FetchAttribute) {
	n := state.notify
	if n == nil || len(n.newMessages) == 0 || n.overflow {
		return nil, nil
	}

	defer func() { n.newMessages = n.newMessages[:0] }()

	if state.snap == nil {
		return nil, nil
	}

	uids := make([]imap.UID, 0, len(n.newMessages))

	for _, id := range n.newMessages {
		if uid, err := state.snap.getMessageUID(id); err == nil {
			uids = append(uids, uid)
		}
	}

	return uids, n.settings.FetchAttributes
}

// NotifyChanges returns the changes of other mailboxes since the last call.
func (state *State) NotifyChanges(ctx context.Context) (NotifyChanges, error) {
	n := state.notify
	if n == nil {
		return NotifyChanges{}, nil
	}

	if n.overflow {
		_, _ = state.SetNotify(ctx, nil, false)

		return NotifyChanges{Overflow: true}, nil
	}

	if len(n.dirty) == 0 && len(n.events) == 0 && len(n.metadata) == 0 {
		return NotifyChanges{}, nil
	}

	old := n.watch

	if n.stale || len(n.events) > 0 {
		watch, err := state.notifyWatch(ctx, n.settings)
		if err != nil {
			return NotifyChanges{}, err
		}

		n.watch, n.stale = watch, false
	}

	var changes NotifyChanges

	lists, err := state.notifyLists(ctx, old)
	if err != nil {
		return NotifyChanges{}, err
	}

	changes.Lists = lists

	if err := stateDBRead(ctx, state, func(ctx context.Context, client db.ReadOnly) error {
		for id, events := range n.dirty {
			mbox, ok := n.watch[id]
			if !ok || mbox.noAccess || mbox.events&events == 0 || state.isSelected(id) {
				continue
			}

			if state.aclEnforcement.Load() {
				if readable, err := state.notifyReadable(ctx, client, id); err != nil {
					return err
				} else if !readable {
					continue
				}
			}

			status, err := state.notifyStatus(ctx, client, id)
			if err != nil {
				return err
			}

			changes.Statuses = append(changes.Statuses, NotifyMailbox{Name: mbox.name, Status: status, Events: mbox.events})
		}

		return nil
	}); err != nil {
		return NotifyChanges{}, err
	}

	slices.SortFunc(changes.Statuses, func(a, b NotifyMailbox) int { return strings.Compare(a.Name, b.Name) })

	changes.Metadata = n.notifyMetadata()

	clear(n.dirty)
	n.events = n.events[:0]
	n.metadata = n.metadata[:0]

	return changes, nil
}

func (n *notifyState) notifyMetadata() []NotifyMetadata {
	var res []NotifyMetadata

	for _, change := range n.metadata {
		if change.Mailbox == "" {
			if n.userEvents&NotifyServerMetadataChange == 0 {
				continue
			}
		} else if mbox, ok := n.byName(n.watch, change.Mailbox); !ok || mbox.noAccess || mbox.events&NotifyMailboxMetadataChange == 0 {
			continue
		}

		idx := slices.IndexFunc(res, func(m NotifyMetadata) bool { return m.Mailbox == change.Mailbox })
		if idx < 0 {
			res = append(res, NotifyMetadata{Mailbox: change.Mailbox})
			idx = len(res) - 1
		}

		for _, entry := range change.Entries {
			if !slices.Contains(res[idx].Entries, entry) {
				res[idx].Entries = append(res[idx].Entries, entry)
			}
		}
	}

	return res
}

// notifyLists turns the mailbox events into LIST responses. A mailbox is reported if a filter that asks for the event
// matched it before or matches it after the event. A created or deleted mailbox's parent is affected too.
func (state *State) notifyLists(ctx context.Context, old map[imap.InternalMailboxID]notifyMailbox) ([]NotifyList, error) {
	n := state.notify

	if len(n.events) == 0 {
		return nil, nil
	}

	var lists []NotifyList

	add := func(list NotifyList) {
		if !slices.ContainsFunc(lists, func(l NotifyList) bool { return l.Name == list.Name && l.OldName == list.OldName }) {
			lists = append(lists, list)
		}
	}

	wants := func(watch map[imap.InternalMailboxID]notifyMailbox, name string, event NotifyEvent) bool {
		mbox, ok := n.byName(watch, name)

		return ok && !mbox.noAccess && mbox.events&event != 0
	}

	addParent := func(name string) {
		if idx := strings.LastIndex(name, state.delimiter); idx > 0 && wants(n.watch, name[:idx], NotifyMailboxName) {
			add(NotifyList{Name: name[:idx]})
		}
	}

	for _, event := range n.events {
		switch event.kind {
		case notifyMailboxCreated:
			if wants(n.watch, event.name, NotifyMailboxName) {
				add(NotifyList{Name: event.name})
				addParent(event.name)
			}

		case notifyMailboxDeleted:
			if mbox, ok := old[event.id]; ok && !mbox.noAccess && mbox.events&NotifyMailboxName != 0 {
				add(NotifyList{Name: mbox.name, Attributes: imap.NewFlagSet(imap.AttrNonExistent)})
				addParent(mbox.name)
			}

		case notifyMailboxRenamed:
			if wants(old, event.oldName, NotifyMailboxName) || wants(n.watch, event.name, NotifyMailboxName) {
				add(NotifyList{Name: event.name, OldName: event.oldName})
			}

		case notifyMailboxSubscription:
			if wants(old, event.name, NotifySubscriptionChange) || wants(n.watch, event.name, NotifySubscriptionChange) {
				add(NotifyList{Name: event.name})
			}
		}
	}

	var names []string

	for _, list := range lists {
		if list.Attributes.Len() == 0 {
			names = append(names, list.Name)
		}
	}

	matches := make(map[string]Match, len(names))

	if len(names) > 0 {
		if err := state.ListExtended(ctx, "", names, ListOptions{ReturnSubscribed: true}, func(res []Match) error {
			for _, match := range res {
				matches[match.Name] = match
			}

			return nil
		}); err != nil {
			return nil, err
		}
	}

	for i := range lists {
		lists[i].Delimiter = state.delimiter

		if lists[i].Attributes.Len() > 0 {
			continue
		}

		if match, ok := matches[lists[i].Name]; ok {
			lists[i].Attributes = match.Atts
		} else {
			lists[i].Attributes = imap.NewFlagSet(imap.AttrNonExistent)
		}
	}

	return lists, nil
}

func (n *notifyState) byName(watch map[imap.InternalMailboxID]notifyMailbox, name string) (notifyMailbox, bool) {
	for _, mbox := range watch {
		if mbox.name == name {
			return mbox, true
		}
	}

	return notifyMailbox{}, false
}

// notifyWatch reads which mailboxes the filters other than SELECTED match. With ACL enforcement, mailboxes without the
// "l" right are left out and those without "r" are marked (RFC 5465 section 3.1).
func (state *State) notifyWatch(ctx context.Context, settings *NotifySettings) (map[imap.InternalMailboxID]notifyMailbox, error) {
	return stateDBReadResult(ctx, state, func(ctx context.Context, client db.ReadOnly) (map[imap.InternalMailboxID]notifyMailbox, error) {
		mailboxes, err := state.visibleMailboxes(ctx, client)
		if err != nil {
			return nil, err
		}

		watch := make(map[imap.InternalMailboxID]notifyMailbox)

		for _, mbox := range mailboxes {
			events := settings.match(mbox.Name, mbox.Subscribed, state.delimiter) &^ NotifyServerMetadataChange
			if events == 0 {
				continue
			}

			entry := notifyMailbox{name: mbox.Name, events: events}

			if state.aclEnforcement.Load() {
				rights, err := state.rights(ctx, &mbox.Mailbox)
				entry.noAccess = err != nil || !strings.ContainsRune(rights, 'r')
			}

			watch[mbox.ID] = entry
		}

		return watch, nil
	})
}

func (settings *NotifySettings) match(name string, subscribed bool, delimiter string) NotifyEvent {
	var events NotifyEvent

	for _, filter := range settings.Filters {
		var ok bool

		switch filter.Kind {
		case NotifyPersonal:
			ok = !slices.ContainsFunc(settings.NotPersonal, func(prefix string) bool {
				return prefix != "" && strings.HasPrefix(name, prefix)
			})

		case NotifySubscribed:
			ok = subscribed

		case NotifySubtree:
			ok = slices.ContainsFunc(filter.Mailboxes, func(root string) bool {
				return name == root || strings.HasPrefix(name, root+delimiter)
			})

		case NotifyMailboxes:
			ok = slices.Contains(filter.Mailboxes, name)
		}

		if ok {
			events |= filter.Events
		}
	}

	return events
}

func (state *State) notifyReadable(ctx context.Context, client db.ReadOnly, id imap.InternalMailboxID) (bool, error) {
	mbox, err := client.GetMailboxByID(ctx, id)
	if err != nil {
		return false, err
	}

	rights, err := state.rights(ctx, mbox)

	return err == nil && strings.ContainsRune(rights, 'l') && strings.ContainsRune(rights, 'r'), nil
}

// notifyStatus reads MESSAGES, UIDNEXT, UIDVALIDITY, UNSEEN and HIGHESTMODSEQ.
func (state *State) notifyStatus(ctx context.Context, client db.ReadOnly, id imap.InternalMailboxID) (MailboxStatus, error) {
	mbox, err := client.GetMailboxByID(ctx, id)
	if err != nil {
		return MailboxStatus{}, err
	}

	status := MailboxStatus{UIDValidity: mbox.UIDValidity}

	if status.Messages, err = client.GetMailboxMessageCount(ctx, id); err != nil {
		return MailboxStatus{}, err
	}

	if status.UIDNext, err = client.GetMailboxUID(ctx, id); err != nil {
		return MailboxStatus{}, err
	}

	if status.Unseen, err = client.GetMailboxUnseenCount(ctx, id); err != nil {
		return MailboxStatus{}, err
	}

	if status.HighestModSeq, err = client.GetMailboxHighestModSeq(ctx, id); err != nil {
		return MailboxStatus{}, err
	}

	return status, nil
}

func (state *State) isSelected(id imap.InternalMailboxID) bool {
	return state.snap != nil && state.snap.mboxID.InternalID == id
}

// notifyObserve records which watched mailboxes an update changes.
func (state *State) notifyObserve(update Update) {
	n := state.notify

	switch u := update.(type) {
	case *ExistsStateUpdate:
		n.mark(u.MboxID, NotifyMessageNew)

	case *responderStateUpdate:
		if f, ok := u.SnapFilter.(*MBoxIDStateFilter); ok && slices.ContainsFunc(u.responders, func(r Responder) bool {
			_, ok := r.(*expunge)
			return ok
		}) {
			n.mark(f.MboxID, NotifyMessageExpunge)
		}

	case *messageFlagsComboStateUpdate:
		for _, update := range u.updates {
			state.notifyObserve(update)
		}

	case *messageFlagsAddedStateUpdate:
		n.markFlags(u.modSeqs)

	case *messageFlagsRemovedStateUpdate:
		n.markFlags(u.modSeqs)

	case *messageFlagsSetStateUpdate:
		n.markFlags(u.modSeqs)

	case *RemoteAddMessageFlagsStateUpdate:
		n.markFlags(u.modSeqs)

	case *RemoteRemoveMessageFlagsStateUpdate:
		n.markFlags(u.modSeqs)

	case *uidValidityBumpedStateUpdate:
		for id := range n.watch {
			n.mark(id, NotifyMessageEvents)
		}

	case *mailboxDeletedStateUpdate:
		n.addEvent(notifyMailboxEvent{kind: notifyMailboxDeleted, id: u.MboxID})

	case *notifyMailboxStateUpdate:
		n.addEvent(u.event)

	case *notifyMetadataStateUpdate:
		n.metadata = append(n.metadata, u.metadata)
		n.checkLimit()
	}
}

func (n *notifyState) mark(id imap.InternalMailboxID, event NotifyEvent) {
	if !n.stale {
		if mbox, ok := n.watch[id]; !ok || mbox.events&event == 0 {
			return
		}
	}

	n.dirty[id] |= event
	n.checkLimit()
}

func (n *notifyState) markFlags(modSeqs *flagModSeqs) {
	if modSeqs == nil {
		return
	}

	for id := range modSeqs.modSeqs {
		n.mark(id, NotifyFlagChange)
	}
}

func (n *notifyState) addEvent(event notifyMailboxEvent) {
	n.events = append(n.events, event)
	n.stale = true
	n.checkLimit()
}

// notifyNewMessage records a message that others added to the selected mailbox, for MessageNew's fetch attributes.
func (state *State) notifyNewMessage(id imap.InternalMessageID) {
	n := state.notify
	if n == nil || n.settings.Selected&NotifyMessageNew == 0 || len(n.settings.FetchAttributes) == 0 {
		return
	}

	n.newMessages = append(n.newMessages, id)
	n.checkLimit()
}

func (n *notifyState) checkLimit() {
	if n.settings.Limit > 0 && len(n.dirty)+len(n.events)+len(n.metadata)+len(n.newMessages) > n.settings.Limit {
		n.overflow = true
	}
}

// notifyIdleResponders returns the responders IDLE sends right away and queues those NOTIFY does not ask for: they
// are sent at the end of the next command, as without NOTIFY.
func (state *State) notifyIdleResponders(responders []Responder) []Responder {
	selected := state.notify.settings.Selected

	if selected == 0 {
		state.res = append(state.res, responders...)

		return nil
	}

	if selected&NotifyFlagChange != 0 {
		return responders
	}

	var push []Responder

	for _, res := range responders {
		if _, ok := res.(*fetch); ok {
			state.res = append(state.res, res)
		} else {
			push = append(push, res)
		}
	}

	return push
}

// notifyMetadataChanged tells the other states that the annotations of a mailbox, or of the server, changed.
func (state *State) notifyMetadataChanged(ctx context.Context, name string, entries []imap.MetadataEntry) error {
	names := make([]string, 0, len(entries))

	for _, entry := range entries {
		names = append(names, entry.Name)
	}

	return stateDBWrite(ctx, state, func(context.Context, db.Transaction) ([]Update, error) {
		return []Update{&notifyMetadataStateUpdate{metadata: NotifyMetadata{Mailbox: name, Entries: names}}}, nil
	})
}
