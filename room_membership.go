package main

import (
	"fmt"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Each joined room has exactly one connection. The foreground view owns the
// active room's state; parked memberships hold a copy of the room-local data
// and continue to reduce incoming packets without rendering.
type roomMembership struct {
	client *wireClient
	state  roomViewState
}

type roomNetworkMsg struct {
	client *wireClient
	msg    tea.Msg
}

func readRoomPacket(client *wireClient) tea.Cmd {
	if client == nil {
		return nil
	}
	return func() tea.Msg {
		return roomNetworkMsg{client: client, msg: readPacket(client)()}
	}
}

type roomReadyMsg struct{ client *wireClient }

func roomReadyCmd(client *wireClient, delay time.Duration) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg { return roomReadyMsg{client: client} })
}

// The registry is shared with main and asynchronous join commands. It ensures
// quitting closes all sockets, even one whose handshake has just completed.
type roomConnectionSet struct {
	mu      sync.Mutex
	clients map[*wireClient]struct{}
	closed  bool
}

func newRoomConnectionSet(client *wireClient) *roomConnectionSet {
	return &roomConnectionSet{clients: map[*wireClient]struct{}{client: {}}}
}

func (s *roomConnectionSet) add(client *wireClient) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		_ = client.conn.Close()
		return false
	}
	s.clients[client] = struct{}{}
	return true
}

func (s *roomConnectionSet) remove(client *wireClient) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, client)
	if client != nil && client.conn != nil {
		_ = client.conn.Close()
	}
}

func (s *roomConnectionSet) closeAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for client := range s.clients {
		if client != nil && client.conn != nil {
			_ = client.conn.Close()
		}
	}
	clear(s.clients)
}

func (m model) membershipFor(client *wireClient) *roomMembership {
	for _, membership := range m.roomMemberships {
		if membership.client == client {
			return membership
		}
	}
	return nil
}

func (m model) handleRoomNetwork(event roomNetworkMsg) (tea.Model, tea.Cmd) {
	membership := m.membershipFor(event.client)
	if event.client == nil || membership == nil {
		// A queued event from a deliberately closed connection cannot mutate
		// a new room, even one recreated with the same name.
		return m, nil
	}
	if packet, ok := event.msg.(messageReceivedMsg); ok && packet.Type == "room_closed" && packet.RoomID == event.client.initialPacket.RoomID {
		delete(m.roomOwnerTokens, packet.RoomID)
		for name, joined := range m.roomMemberships {
			if joined == membership {
				delete(m.roomMemberships, name)
				break
			}
		}
		m.roomConnections.remove(event.client)
		if event.client == m.client {
			m.connected = false
			m.roomCloseRedirect = roomDisplayName(RoomInfo{Name: m.room})
			m.roomControlView = false
			if !m.roomJoinPending {
				return m.redirectFromClosedRoom()
			}
		} else if m.roomsOpen {
			m.requestRooms()
		}
		return m, nil
	}
	if _, closed := event.msg.(connectionClosedMsg); closed {
		for name, joined := range m.roomMemberships {
			if joined == membership {
				delete(m.roomMemberships, name)
				break
			}
		}
		m.roomConnections.remove(event.client)
		if event.client == m.client {
			if m.quitting {
				return m, tea.Quit
			}
			m.connected = false
			m.status = "Disconnected"
		}
		return m, nil
	}
	if event.client == m.client {
		cmd := m.applyRoomNetwork(event.msg, true)
		return m, tea.Batch(readRoomPacket(event.client), cmd)
	}
	// A lightweight model shares the same packet reduction code, but has no
	// terminal size (no rendered row cache) or effects. Only room-local state
	// survives. This also keeps polls up to date instead of buffering every
	// intermediate vote/typing/roster event for later replay.
	parked := model{
		roomViewState: membership.state,
		cfg:           m.cfg,
		styles:        m.styles,
		fxDisabled:    true,
		client:        event.client,
	}
	parked.applyRoomNetwork(event.msg, false)
	membership.state = parked.roomViewState
	return m, readRoomPacket(event.client)
}

type roomJoinResult struct {
	info   RoomInfo
	client *wireClient
	err    error
}

func (m *model) beginRoomJoin(info RoomInfo, action string, history bool) tea.Cmd {
	if m.roomJoinPending {
		return nil
	}
	if (!m.connected && m.roomCloseRedirect == "") || m.client == nil || !m.client.initialPacket.RoomBrowser {
		m.roomJoinError = "Room browsing requires an updated Zealot daemon."
		return nil
	}
	if action == "join" && info.Name == m.room && m.connected {
		m.splashOpen = false
		m.roomsOpen = false
		m.roomRefreshGeneration++
		m.roomRefreshPending = false
		return nil
	}
	if action == "join" {
		if joined := m.roomMemberships[info.Name]; joined != nil && (info.ID == "" || info.ID == joined.client.initialPacket.RoomID) {
			cmd := m.activateRoom(joined, false)
			if m.connected || m.roomCloseRedirect == "" {
				return cmd
			}
			m.roomConnections.remove(joined.client)
			delete(m.roomMemberships, info.Name)
		}
	}
	m.roomJoinPending = true
	m.roomJoinError = ""
	user := User{Name: m.cfg.Name, Color: m.cfg.UserColor}
	connections := m.roomConnections
	ownerToken := m.roomOwnerTokens[info.ID]
	return func() tea.Msg {
		client, err := connectBrowserRoom(info, user, action, history, ownerToken)
		if err == nil && !connections.add(client) {
			return roomJoinResult{info: info, err: fmt.Errorf("session closed")}
		}
		return roomJoinResult{info: info, client: client, err: err}
	}
}

func (m model) finishRoomJoin(result roomJoinResult) (tea.Model, tea.Cmd) {
	m.roomJoinPending = false
	if result.err != nil {
		m.roomJoinError = result.err.Error()
		if m.roomCloseRedirect != "" && result.info.Name != "lobby" {
			return m.redirectFromClosedRoom()
		}
		if m.roomCloseRedirect != "" {
			m.status = "Room closed; reconnect to default"
			m.roomCloseRedirect = ""
		}
		return m, nil
	}
	client := result.client
	if client == nil {
		m.roomJoinError = "Room connection failed."
		return m, nil
	}
	if m.quitting {
		m.roomConnections.remove(client)
		return m, tea.Quit
	}
	m.captureRoomOwnership(client)
	name := client.initialPacket.Room
	if previous := m.roomMemberships[name]; previous != nil {
		// An existing room instance has been replaced. Never combine histories.
		m.roomConnections.remove(previous.client)
	}
	joined := &roomMembership{
		client: client,
		state: roomViewState{
			room: name, roomExplicit: name != "lobby",
			historyEnabled: client.initialPacket.AddHistory,
			roomOwner:      client.initialPacket.RoomOwnerToken != "",
			user:           client.initialPacket.User,
			typing:         make(map[string]User),
			privateTyping:  make(map[string]User),
		},
	}
	if client.initialPacket.RoomSettings != nil {
		joined.state.roomSettings = *client.initialPacket.RoomSettings
	}
	m.roomMemberships[name] = joined
	cmd := m.activateRoom(joined, true)
	return m, cmd
}

func (m *model) activateRoom(joined *roomMembership, fresh bool) tea.Cmd {
	if joined == nil || joined.client == m.client {
		return nil
	}
	if !fresh {
		if err := joined.client.send(Packet{Type: "away", Away: false}); err != nil {
			m.roomJoinError = err.Error()
			return nil
		}
	}
	if previous := m.membershipFor(m.client); previous != nil {
		// Keep any unsent text and reply target strictly within the old room.
		m.draft = m.input.Value()
		previous.state = m.roomViewState
		_ = previous.client.send(Packet{Type: "away", Away: true})
	}
	if m.roomCreating {
		m.cancelRoomCreation()
	}
	m.roomCreating = false
	m.client = joined.client
	m.roomViewState = joined.state
	m.roomJoinError = ""
	m.connected = true
	m.status = "Connected"
	m.roomsOpen = false
	m.roomRefreshGeneration++
	m.roomRefreshPending = false
	m.roomDividerDrag = false
	m.roomRailDrag = 0
	m.splashOpen = false
	m.usersOpen = false
	m.roomControlView = false
	m.roomCloseConfirm = false
	m.roomControlStatus = ""
	m.usersScroll = 0
	m.longReader = nil
	m.longReaderLines = nil
	m.hoveredMessageID = ""
	m.highlightedMessageID = ""
	m.navigationHighlightGeneration++
	m.pollHoveredID = ""
	m.pollHoveredOption = 0
	m.userActivity = make(map[string]int)
	m.inputSelecting = false
	m.isTyping = false
	m.typingWhisperTarget = ""
	m.typingTimerPending = false
	m.typingGeneration++
	m.longSendConfirm = false
	m.longSendConfirmGeneration++
	m.unreadFlashGeneration++
	m.unreadFlashPhase = 0
	m.sendFeedback = false
	m.sendFeedbackGeneration++
	m.scrollDragging = false
	m.scrollbarHoldDirection = 0
	m.scrollbarHoldGeneration++
	m.terminalReveals = nil
	m.fxFading = nil
	m.fxInterrogationAmount = 0
	m.fxInterrogationLast = time.Time{}
	m.fxTickPending = false
	m.fxTickGeneration++
	m.resetChatFXSimulation()
	m.input.Reset()
	m.input.CharLimit = maxLongMessage
	m.input.SetValue(m.draft)
	if !m.longComposerDraft() {
		m.input.CharLimit = maxMessage
	}
	m.input.Focus()
	m.refreshMentionUsernames()
	m.resizeInput()
	m.rebuildMessageCache()
	m.clampScroll()
	if m.roomCloseRedirect != "" {
		m.appendMessage(Packet{Type: "system", Text: "Room " + m.roomCloseRedirect + " was closed.", Time: time.Now().UTC()})
		m.roomCloseRedirect = ""
	}
	var read tea.Cmd
	if fresh {
		read = readRoomPacket(m.client)
	}
	return tea.Batch(read, m.startCursorBlink(), m.ensureChatFXTick())
}

func (m *model) captureRoomOwnership(client *wireClient) {
	if token := client.initialPacket.RoomOwnerToken; token != "" && client.initialPacket.RoomID != "" {
		if m.roomOwnerTokens == nil {
			m.roomOwnerTokens = make(map[string]string)
		}
		m.roomOwnerTokens[client.initialPacket.RoomID] = token
	}
}

func (m model) redirectFromClosedRoom() (tea.Model, tea.Cmd) {
	cmd := m.beginRoomJoin(RoomInfo{Name: "lobby"}, "join", false)
	return m, cmd
}
