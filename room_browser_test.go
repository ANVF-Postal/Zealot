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
	columns := m.roomColumns(left - m.scrollbarColumns())
	name := columns.widths[0]
	if columns.arrow != 1 {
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

func TestRoomBrowserSortColumnsAndRefresh(t *testing.T) {
	m, _ := browserTestModel(t, 100)
	m.openRoomBrowser()
	original := []RoomInfo{
		{Name: "zebra", ID: "z", Online: 12, Away: 10},
		{Name: "lobby", ID: "l", Online: 3, Away: 1, HistoryEnabled: true},
		{Name: "tea_room", ID: "t", Online: 6, Away: 1, HistoryEnabled: true},
		{Name: "alpha", ID: "a", Online: 4, Away: 2},
	}
	m.updateRoomDirectory(original)
	check := func(want ...string) {
		t.Helper()
		for i, name := range want {
			if m.roomEntries[i].Name != name {
				t.Fatalf("sort order: %+v, want %v", m.roomEntries, want)
			}
		}
	}
	check("alpha", "lobby", "tea_room", "zebra")
	selected, _ := m.selectedRoom()
	if selected.ID != "l" {
		t.Fatal("did not preserve default initial selection")
	}
	details := selected
	m.roomDetails = &details
	left, _ := m.roomWidths()
	width := left - m.scrollbarColumns()
	columns := m.roomColumns(width)
	for _, tc := range []struct {
		field roomSortField
		want  []string
	}{
		{roomSortOnline, []string{"tea_room", "alpha", "lobby", "zebra"}},
		{roomSortTotal, []string{"zebra", "tea_room", "alpha", "lobby"}},
		{roomSortHistory, []string{"lobby", "tea_room", "alpha", "zebra"}},
		{roomSortName, []string{"alpha", "lobby", "tea_room", "zebra"}},
	} {
		m.roomBrowserClick(m.themeBrowserContentStartX()+columns.start(int(tc.field)), 3)
		check(tc.want...)
		got, _ := m.selectedRoom()
		if got.ID != "l" || m.roomDetails != &details {
			t.Fatal("sort lost identity or info pane")
		}
	}
	if original[0].Name != "zebra" {
		t.Fatal("sort mutated wire snapshot")
	}
	m.setRoomSort(roomSortOnline)
	original[0].Away = 0
	m.updateRoomDirectory(original)
	check("zebra", "tea_room", "alpha", "lobby")
	got, _ := m.selectedRoom()
	if got.ID != "l" {
		t.Fatal("refresh switched selection")
	}
	lines := stripANSISequences(strings.Join(m.roomInfoRows(), "\n"))
	if !strings.Contains(lines, "Online users: 2") || !strings.Contains(lines, "Total users: 3") {
		t.Fatalf("incorrect active/total statistic: %s", lines)
	}
	header := stripANSISequences(m.renderRoomDirectoryHeader(width))
	if !strings.Contains(header, "Online Total History") {
		t.Fatalf("smushed header: %q", header)
	}
	if f, ok := m.roomHeaderAt(m.themeBrowserContentStartX()+columns.start(2)-1, 3); ok {
		t.Fatalf("separator activates header %d", f)
	}
	before := m.renderRoomDirectoryHeader(width)
	m.applyMouseMotion(m.themeBrowserContentStartX()+columns.start(1), 3)
	after := m.renderRoomDirectoryHeader(width)
	if before == after || stripANSISequences(before) != stripANSISequences(after) {
		t.Fatal("hover did not style header without changing geometry")
	}
	if m.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatal("browser did not request passive hover")
	}
	m.applyMouseMotion(m.themeBrowserContentStartX()+columns.start(1), 4)
	if before != m.renderRoomDirectoryHeader(width) {
		t.Fatal("hover stuck after pointer left")
	}
}

func TestRoomDirectoryColumnGeometryAtNarrowWidths(t *testing.T) {
	for _, w := range []int{100, 60, 48, 36, 26, 20, 12, 8, 4, 1} {
		m, _ := browserTestModel(t, w)
		m.openRoomBrowser()
		m.updateRoomDirectory([]RoomInfo{{Name: "lobby", ID: "lobby-1", Online: 12, Away: 4, HistoryEnabled: true}})
		left, _ := m.roomWidths()
		width := max(0, left-m.scrollbarColumns())
		header := m.renderRoomDirectoryHeader(width)
		row := m.renderRoomDirectoryRow(m.roomEntries[0], 0, width)
		if lipgloss.Width(header) != width || lipgloss.Width(row) != width {
			t.Fatalf("width %d: expected %d, header %d row %d", w, width, lipgloss.Width(header), lipgloss.Width(row))
		}
		c := m.roomColumns(width)
		for i, n := range c.widths {
			if n > 0 {
				if field, ok := m.roomHeaderAt(m.themeBrowserContentStartX()+c.start(i), 3); !ok || int(field) != i {
					t.Fatalf("width %d: header %d hitbox not aligned", w, i)
				}
			}
		}
	}
}

func TestRoomCreationArrowKeysAndAlignment(t *testing.T) {
	m, _ := browserTestModel(t, 100)
	m.client.initialPacket.RoomLifecycle = true
	m.openRoomBrowser()
	m.input.SetValue("chat draft")
	m.beginRoomCreation()
	// Typing the name, including spaces, still uses the actual textarea.
	for _, r := range "Tea Room" {
		m.roomBrowserKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if got := m.input.Value(); got != "Tea Room" {
		t.Fatalf("room name %q", got)
	}
	press := func(code rune) { m.roomBrowserKey(tea.KeyPressMsg{Code: code}) }
	press(tea.KeyDown)
	if m.roomCreateFocus != 0 {
		t.Fatal("Down from composer did not reach history")
	}
	press(tea.KeyRight)
	press(tea.KeyDown)
	press(tea.KeyEnter)
	press(tea.KeyDown)
	press(tea.KeyRight)
	if !m.roomCreateHistory || !m.roomCreateSettings.Persistent || m.roomCreateSettings.AutoCloseSeconds != 7*86400 {
		t.Fatalf("arrow toggles failed: %+v", m.roomCreateSettings)
	}
	press(tea.KeyLeft)
	if m.roomCreateSettings.AutoCloseSeconds != defaultRoomIdleSeconds {
		t.Fatal("reverse time cycle failed")
	}
	press(tea.KeyDown)
	press(tea.KeyEnter)
	if !m.roomCreateSettings.AnyoneCanClose {
		t.Fatal("shared close setting not toggled")
	}
	rows := m.roomCreationRows()
	if rows[2] != "" || rows[m.roomCreationActionRow()-1] != "" {
		t.Fatal("missing blank separators")
	}
	first := -1
	for i := 0; i < 4; i++ {
		line := stripANSISequences(rows[roomCreateFirstRow+i])
		index := strings.Index(line, "[")
		if first == -1 {
			first = index
		}
		if index != first || index < 0 {
			t.Fatalf("misaligned option: %q", line)
		}
		if strings.Contains(line, "(F") || strings.Contains(line, "(Tab)") {
			t.Fatal("function-key label retained")
		}
	}
	press(tea.KeyDown)
	if m.roomCreateFocus != 4 {
		t.Fatal("Cancel not reached")
	}
	press(tea.KeyRight)
	if m.roomCreateFocus != 5 {
		t.Fatal("Create & Join not reachable by Right")
	}
	press(tea.KeyLeft)
	press(tea.KeyEnter)
	if m.roomCreating || m.input.Value() != "chat draft" {
		t.Fatal("cancel lost original composer draft")
	}
}

func TestRoomCreationSmallViewportAndMouse(t *testing.T) {
	m, _ := browserTestModel(t, 30)
	m.client.initialPacket.RoomLifecycle = true
	m.height = 12
	m.resizeInput()
	m.openRoomBrowser()
	m.beginRoomCreation()
	m.input.SetValue("Tea Room")
	press := func(code rune) { m.roomBrowserKey(tea.KeyPressMsg{Code: code}) }
	press(tea.KeyUp)
	if m.roomCreateFocus != 5 || m.roomCreationActionRow()-m.roomCreationOffset() >= m.messageHeight() {
		t.Fatal("action did not scroll into view")
	}
	press(tea.KeyUp)
	if m.roomCreateFocus != 3 {
		t.Fatal("Up did not return to options")
	}
	// Clicking the option at its scrolled screen row toggles only that option.
	y := 2 + roomCreateFirstRow + 3 - m.roomCreationOffset()
	m.roomBrowserClick(m.themeBrowserContentStartX()+1, y)
	if !m.roomCreateSettings.AnyoneCanClose {
		t.Fatal("scrolled click missed target")
	}
	if m.input.Value() != "Tea Room" {
		t.Fatal("navigation changed name")
	}
}
