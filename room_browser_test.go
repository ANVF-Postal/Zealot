package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func browserTestClient(name, id string) (*wireClient, *bytes.Buffer) {
	out := new(bytes.Buffer)
	return &wireClient{enc: json.NewEncoder(out), initialPacket: Packet{
		Type: "welcome", Room: name, RoomID: id, RoomBrowser: true,
		User: User{Name: "Daniel"},
	}}, out
}
func browserTestModel(t *testing.T, width int) (model, *bytes.Buffer) {
	t.Helper()
	client, out := browserTestClient("lobby", "lobby-1")
	cfg := defaultConfig()
	cfg.Name = "Daniel"
	m := newModel(cfg, "lobby", false, client)
	m.width, m.height = width, 24
	m.resizeInput()
	return m, out
}
func addBrowserTestMembership(m *model, name, id string) (*roomMembership, *bytes.Buffer) {
	client, out := browserTestClient(name, id)
	joined := &roomMembership{client: client, state: roomViewState{
		room: name, roomExplicit: true, user: client.initialPacket.User,
		typing: make(map[string]User), privateTyping: make(map[string]User),
	}}
	m.roomMemberships[name] = joined
	return joined, out
}
func TestRetainedMembershipReceivesMessagesWhileAway(t *testing.T) {
	m, lobbyWire := browserTestModel(t, 100)
	lobby := m.roomMemberships["lobby"]
	teaRoom, teaWire := addBrowserTestMembership(&m, "tea", "tea-1")
	m.appendMessage(interactionTestPacket("first", "Before switching"))
	m.input.SetValue("draft for default")
	m.replyTargetID = "first"
	m.activateRoom(teaRoom, false)
	if m.room != "tea" || len(m.messages) != 0 || m.input.Value() != "" || m.replyTargetID != "" {
		t.Fatalf("room switch leaked state: room=%s messages=%v draft=%q reply=%q", m.room, m.messages, m.input.Value(), m.replyTargetID)
	}
	var presence Packet
	if err := json.NewDecoder(lobbyWire).Decode(&presence); err != nil || presence.Type != "away" || !presence.Away {
		t.Fatalf("lobby did not receive away: %+v (%v)", presence, err)
	}
	presence = Packet{}
	if err := json.NewDecoder(teaWire).Decode(&presence); err != nil || presence.Type != "away" || presence.Away {
		t.Fatalf("tea room did not receive active: %+v (%v)", presence, err)
	}
	for _, packet := range []Packet{
		interactionTestPacket("during", "Message sent in my absence"),
		{Type: "users", Users: []User{{Name: "Alice"}, {Name: "Daniel", Away: true}}},
		{Type: "poll_result", ID: "poll", Poll: &PollData{ID: "poll", Version: 1, Question: "Tea?", Options: []string{"Yes", "No"}}},
		{Type: "poll_result", ID: "poll", Poll: &PollData{ID: "poll", Version: 2, Question: "Tea?", Options: []string{"Yes", "No"}, Total: 1}},
	} {
		next, _ := m.Update(roomNetworkMsg{client: lobby.client, msg: messageReceivedMsg(packet)})
		m = next.(model)
	}
	if len(m.messages) != 0 || len(m.onlineUsers) != 0 {
		t.Fatal("background packets affected foreground")
	}
	m.appendMessage(interactionTestPacket("tea-1", "Tea chat"))
	m.input.SetValue("tea draft")
	m.activateRoom(lobby, false)
	if m.room != "lobby" || m.input.Value() != "draft for default" || m.replyTargetID != "first" {
		t.Fatalf("returning did not restore room draft and reply: %q, %q, %q", m.room, m.input.Value(), m.replyTargetID)
	}
	if len(m.messages) != 3 || m.messages[1].ID != "during" || m.messages[2].Poll == nil || m.messages[2].Poll.Version != 2 {
		t.Fatalf("parked transcript/poll state incomplete: %+v", m.messages)
	}
	if len(m.onlineUsers) != 2 || !m.onlineUsers[1].Away || teaRoom.state.draft != "tea draft" || len(teaRoom.state.messages) != 1 {
		t.Fatal("parked membership state was not preserved")
	}
	next, _ := m.Update(roomNetworkMsg{client: teaRoom.client, msg: connectionClosedMsg{}})
	m = next.(model)
	if !m.connected || m.roomMemberships["tea"] != nil {
		t.Fatal("background disconnect affected foreground")
	}
	next, _ = m.Update(roomNetworkMsg{client: teaRoom.client, msg: messageReceivedMsg(interactionTestPacket("stale", "stale"))})
	if len(next.(model).messages) != 3 {
		t.Fatal("stale socket event mutated active transcript")
	}
}
func TestRoomBrowserCompactInfoAndResize(t *testing.T) {
	m, _ := browserTestModel(t, 36)
	m.openRoomBrowser()
	m.updateRoomDirectory([]RoomInfo{{Name: "lobby", ID: "lobby-1"}, {Name: "tea", ID: "tea-1", Online: 23, HistoryEnabled: true}})
	if !m.roomCompact() {
		t.Fatal("expected compact room layout")
	}
	left, _ := m.roomWidths()
	name, _, _, arrow := m.roomColumns(left - m.scrollbarColumns())
	if arrow != 1 {
		t.Fatal("missing compact info arrow")
	}
	m.roomBrowserClick(m.themeBrowserContentStartX()+name, 5)
	if !m.roomCompactInfo || m.roomSelected != 1 || !m.roomsOpen {
		t.Fatal("compact arrow did not select and show info")
	}
	details := m.roomEntries[1]
	for i := 0; i < 23; i++ {
		details.Users = append(details.Users, User{Name: fmt.Sprintf("User-%02d", i)})
	}
	m.roomDetails = &details
	lines := stripANSISequences(strings.Join(m.roomInfoRows(), "\n"))
	if !strings.Contains(lines, "User-19") || strings.Contains(lines, "User-20") || !strings.Contains(lines, "3 remaining") {
		t.Fatalf("incorrect roster truncation: %s", lines)
	}
	m.roomBrowserKey(tea.KeyPressMsg{Code: 's', Text: "s"})
	if !strings.Contains(strings.Join(m.roomInfoRows(), "\n"), "User-22") {
		t.Fatal("show more failed")
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = next.(model)
	left, right := m.roomWidths()
	if m.roomCompactInfo || right == 0 {
		t.Fatal("wide layout did not restore split")
	}
	m.setRoomDivider(m.themeBrowserContentStartX() + left - 8)
	adjusted, _ := m.roomWidths()
	if adjusted >= left {
		t.Fatalf("divider failed: %d -> %d", left, adjusted)
	}
	for _, line := range strings.Split(m.renderRoomBrowser(), "\n") {
		if lipgloss.Width(line) > m.width {
			t.Fatalf("render exceeds width: %d > %d", lipgloss.Width(line), m.width)
		}
	}
}
func TestRoomBrowserDoubleClickOnlyJoinsNameAndLeave(t *testing.T) {
	m, _ := browserTestModel(t, 100)
	teaRoom, _ := addBrowserTestMembership(&m, "tea", "tea-1")
	m.openRoomBrowser()
	m.updateRoomDirectory([]RoomInfo{{Name: "lobby", ID: "lobby-1"}, {Name: "tea", ID: "tea-1"}})
	x := m.themeBrowserContentStartX()
	m.roomBrowserClick(x, 5)
	if m.room != "lobby" || m.roomSelected != 1 {
		t.Fatal("single click should only select")
	}
	m.roomBrowserClick(x, 5)
	if m.room != "tea" || m.roomsOpen {
		t.Fatal("double click did not join retained membership")
	}
	m.openRoomBrowser()
	m.updateRoomDirectory([]RoomInfo{{Name: "lobby", ID: "lobby-1"}, {Name: "tea", ID: "tea-1"}})
	m.selectRoom(0)
	m.leaveSelectedRoom()
	if m.roomMemberships["lobby"] != nil || m.roomMemberships["tea"] != teaRoom || !m.connected {
		t.Fatal("leave failed to release only selected parked membership")
	}
}
