package main

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func waitRoomCondition(t *testing.T, s *server, name string, condition func(*RoomInfo) bool) *RoomInfo {
	t.Helper()
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		info := s.inspectRoom(name, "")
		if condition(info) {
			return info
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("condition did not become true for %s: %+v", name, s.inspectRoom(name, ""))
	return nil
}

func TestPersistentRoomExpiryAndOwnerCapability(t *testing.T) {
	s := newServer()
	owner := startRoomTestPeer(t, s, Packet{Room: "tea room", RoomAction: "create", User: User{Name: "Daniel"}, AddHistory: true,
		RoomSettings: &RoomSettings{Persistent: true, AutoCloseSeconds: 1}})
	welcome := owner.packet(t, "welcome")
	if welcome.Room != "tea_room" || !welcome.RoomLifecycle || welcome.RoomOwnerToken == "" || welcome.RoomSettings == nil || !welcome.RoomSettings.Persistent {
		t.Fatalf("invalid welcome: %+v", welcome)
	}
	owner.packet(t, "history_end")
	owner.send(t, Packet{Type: "message", Text: "history survives"})
	owner.wait(t, func(p Packet) bool { return p.Type == "message" && p.Text == "history survives" })
	visitor := startRoomTestPeer(t, s, Packet{Room: "tea room", RoomAction: "join", RoomID: welcome.RoomID, User: User{Name: "Daniel"}})
	vw := visitor.packet(t, "welcome")
	if vw.RoomOwnerToken != "" {
		t.Fatal("owner token leaked to same-name visitor")
	}
	visitor.wait(t, func(p Packet) bool { return p.Type == "message" && p.Text == "history survives" })
	visitor.packet(t, "history_end")
	visitor.send(t, Packet{Type: "room_settings", RoomID: welcome.RoomID, RoomSettings: &RoomSettings{AnyoneCanClose: true}})
	visitor.packet(t, "room_control_error")
	visitor.send(t, Packet{Type: "room_close", RoomID: welcome.RoomID})
	visitor.packet(t, "room_control_error")
	owner.send(t, Packet{Type: "away", Away: true})
	waitRoomCondition(t, s, "tea_room", func(i *RoomInfo) bool { return i != nil && i.Away == 1 })
	if info := s.inspectRoom("tea_room", ""); info.IdleDeadline != nil {
		t.Fatal("away membership started idle timer")
	}
	_ = owner.conn.Close()
	waitRoomCondition(t, s, "tea_room", func(i *RoomInfo) bool { return i != nil && i.Online == 1 })
	_ = visitor.conn.Close()
	first := waitRoomCondition(t, s, "tea_room", func(i *RoomInfo) bool { return i != nil && i.Online == 0 && i.IdleDeadline != nil })
	restored := startRoomTestPeer(t, s, Packet{Room: "tea_room", RoomAction: "join", RoomID: welcome.RoomID, RoomOwnerToken: welcome.RoomOwnerToken, User: User{Name: "New name"}})
	rw := restored.packet(t, "welcome")
	if rw.RoomOwnerToken != welcome.RoomOwnerToken {
		t.Fatal("capability did not restore owner")
	}
	restored.wait(t, func(p Packet) bool { return p.Type == "message" && p.Text == "history survives" })
	restored.packet(t, "history_end")
	time.Sleep(time.Until(*first.IdleDeadline) + 50*time.Millisecond)
	if info := s.inspectRoom("tea_room", ""); info == nil || info.IdleDeadline != nil || info.Online != 1 {
		t.Fatalf("old deadline fired after rejoin: %+v", info)
	}
	_ = restored.conn.Close()
	waitRoomCondition(t, s, "tea_room", func(i *RoomInfo) bool { return i == nil })
}

func TestPersistentRoomSettingsAndOccupiedClose(t *testing.T) {
	s := newServer()
	owner := startRoomTestPeer(t, s, Packet{Room: "tea room", RoomAction: "create", User: User{Name: "Owner"}})
	w := owner.packet(t, "welcome")
	owner.packet(t, "history_end")
	member := startRoomTestPeer(t, s, Packet{Room: "tea_room", RoomAction: "join", RoomID: w.RoomID, User: User{Name: "Member"}})
	member.packet(t, "welcome")
	member.packet(t, "history_end")
	owner.send(t, Packet{Type: "room_settings", RoomID: "stale", RoomSettings: &RoomSettings{Persistent: true}})
	owner.packet(t, "room_control_error")
	settings := RoomSettings{Persistent: true, AnyoneCanClose: true}
	owner.send(t, Packet{Type: "room_settings", RoomID: w.RoomID, RoomSettings: &settings})
	for _, p := range []*roomTestPeer{owner, member} {
		if got := p.packet(t, "room_settings"); got.RoomSettings == nil || *got.RoomSettings != settings {
			t.Fatal("setting update not broadcast")
		}
	}
	member.send(t, Packet{Type: "room_close", RoomID: w.RoomID})
	for _, p := range []*roomTestPeer{owner, member} {
		if got := p.packet(t, "room_closed"); got.RoomID != w.RoomID {
			t.Fatal("closure had wrong room ID")
		}
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		s.mu.Lock()
		gone := s.rooms["tea_room"] == nil
		s.mu.Unlock()
		if gone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("closed room not removed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// The same name can be created again, but an old instance ID cannot join it.
	retry := startRoomTestPeer(t, s, Packet{Room: "tea_room", RoomAction: "create"})
	if retry.packet(t, "welcome").RoomID == w.RoomID {
		t.Fatal("closed instance reused")
	}
	lobby := startRoomTestPeer(t, s, Packet{Room: "lobby"})
	lw := lobby.packet(t, "welcome")
	lobby.send(t, Packet{Type: "room_close", RoomID: lw.RoomID})
	lobby.packet(t, "room_control_error")
}

func TestPersistentRoomNoHistoryEmptyAndRejoin(t *testing.T) {
	s := newServer()
	p := startRoomTestPeer(t, s, Packet{Room: "empty", RoomAction: "create", RoomSettings: &RoomSettings{Persistent: true}})
	w := p.packet(t, "welcome")
	p.packet(t, "history_end")
	p.send(t, Packet{Type: "message", Text: "never replay"})
	p.wait(t, func(p Packet) bool { return p.Type == "message" && p.Text == "never replay" })
	_ = p.conn.Close()
	info := waitRoomCondition(t, s, "empty", func(i *RoomInfo) bool { return i != nil && i.Online == 0 })
	if info.IdleDeadline != nil {
		t.Fatal("never auto-close has a deadline")
	}
	p2 := startRoomTestPeer(t, s, Packet{Room: "empty", RoomAction: "join", RoomID: w.RoomID})
	p2.packet(t, "welcome")
	got := p2.wait(t, func(p Packet) bool { return p.Type == "message" || p.Type == "history_end" })
	if got.Type != "history_end" {
		t.Fatal("persistent room stored no-history messages")
	}
}

func TestRoomNamesAndClosureRedirect(t *testing.T) {
	for _, name := range []string{"tea room", "tea_room", "a room with spaces"} {
		if !validRoomName(name) {
			t.Fatalf("rejected %q", name)
		}
	}
	for _, name := range []string{"bad!name", "a\nb", strings.Repeat("a", 65)} {
		if validRoomName(name) {
			t.Fatalf("accepted %q", name)
		}
	}
	if cleanRoom("tea room") != "tea_room" || roomDisplayName(RoomInfo{Name: "tea_room"}) != "tea room" {
		t.Fatal("room space mapping failed")
	}
	m, _ := browserTestModel(t, 100)
	lobby := m.roomMemberships["lobby"]
	room, _ := addBrowserTestMembership(&m, "tea_room", "tea-1")
	m.activateRoom(room, false)
	next, _ := m.Update(roomNetworkMsg{client: room.client, msg: messageReceivedMsg(Packet{Type: "room_closed", RoomID: "tea-1"})})
	m = next.(model)
	if m.client != lobby.client || m.room != "lobby" || !m.connected || m.roomMemberships["tea_room"] != nil {
		t.Fatal("closure did not restore default membership")
	}
	if len(m.messages) == 0 || !strings.Contains(m.messages[len(m.messages)-1].Text, "tea room") {
		t.Fatal("missing closure notice")
	}
}

func TestRoomControlUsesAuthoritativeSettingsAndConfirmation(t *testing.T) {
	m, wire := browserTestModel(t, 90)
	m.room = "tea_room"
	m.client.initialPacket.RoomLifecycle = true
	m.roomOwner = true
	m.usersOpen = true
	m.openRoomControl()
	if !m.roomControlView {
		t.Fatal("missing owner view")
	}
	m.roomControlKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.roomSettings.Persistent {
		t.Fatal("optimistically changed authoritative settings")
	}
	if !strings.Contains(wire.String(), "\"persistent\":true") {
		t.Fatal("missing persistence toggle")
	}
	m.roomControlStatus = "Settings updated."
	m.roomControlSelected = 3
	wire.Reset()
	m.activateRoomControl()
	if !m.roomCloseConfirm || wire.Len() != 0 {
		t.Fatal("close did not require confirmation")
	}
	m.activateRoomControl()
	if !strings.Contains(wire.String(), "\"room_close\"") {
		t.Fatal("confirmed close did not send request")
	}
}

func TestVerifiedOwnerIdentityCannotBeSpoofed(t *testing.T) {
	room := &roomState{clients: make(map[string]*serverClient)}
	if !room.claimOwner(1000, true, "") {
		t.Fatal("creator denied")
	}
	token := room.ownerToken
	if room.claimOwner(1001, true, token) || room.claimOwner(1000, false, token) {
		t.Fatal("verified ownership bypassed")
	}
	if !room.claimOwner(1000, true, "") {
		t.Fatal("same UID cannot recover")
	}
	room.clients["owner"] = &serverClient{owner: true}
	if room.claimOwner(1000, true, "") {
		t.Fatal("duplicate owner socket allowed")
	}
}
