package main

import (
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

type roomTestPeer struct {
	conn net.Conn
	enc  *json.Encoder
	in   chan Packet
}

func startRoomTestPeer(t *testing.T, s *server, hello Packet) *roomTestPeer {
	t.Helper()
	serverConn, peerConn := net.Pipe()
	done := make(chan struct{})
	go func() { s.handle(serverConn); close(done) }()
	p := &roomTestPeer{conn: peerConn, enc: json.NewEncoder(peerConn), in: make(chan Packet, 256)}
	t.Cleanup(func() {
		_ = peerConn.Close()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Error("daemon handler did not exit")
		}
	})
	go func() {
		defer close(p.in)
		d := json.NewDecoder(peerConn)
		for {
			var packet Packet
			if d.Decode(&packet) != nil {
				return
			}
			p.in <- packet
		}
	}()
	hello.Type = "hello"
	p.send(t, hello)
	return p
}

func (p *roomTestPeer) send(t *testing.T, packet Packet) {
	t.Helper()
	_ = p.conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
	if err := p.enc.Encode(packet); err != nil {
		t.Fatal(err)
	}
}

func (p *roomTestPeer) wait(t *testing.T, match func(Packet) bool) Packet {
	t.Helper()
	timeout := time.After(4 * time.Second)
	for {
		select {
		case packet, ok := <-p.in:
			if !ok {
				t.Fatal("connection closed before expected packet")
			}
			if match(packet) {
				return packet
			}
		case <-timeout:
			t.Fatal("timed out waiting for packet")
		}
	}
}

func (p *roomTestPeer) packet(t *testing.T, kind string) Packet {
	t.Helper()
	return p.wait(t, func(packet Packet) bool { return packet.Type == kind })
}

func TestDirectoryAndAwayMembershipWithoutHistory(t *testing.T) {
	s := newServer()
	daniel := startRoomTestPeer(t, s, Packet{Room: "lobby", User: User{Name: "Daniel"}})
	welcome := daniel.packet(t, "welcome")
	if !welcome.RoomBrowser || welcome.RoomID == "" || welcome.AddHistory {
		t.Fatalf("unexpected welcome: %#v", welcome)
	}
	daniel.packet(t, "history_end")
	alex := startRoomTestPeer(t, s, Packet{Room: "lobby", User: User{Name: "Alex"}})
	alex.packet(t, "welcome")
	alex.packet(t, "history_end")
	daniel.send(t, Packet{Type: "typing", Typing: true})
	alex.wait(t, func(p Packet) bool { return p.Type == "typing" && p.User.Name == "Daniel" && p.Typing })
	daniel.send(t, Packet{Type: "away", Away: true})
	roster := alex.wait(t, func(p Packet) bool {
		if p.Type != "users" {
			return false
		}
		for _, user := range p.Users {
			if user.Name == "Daniel" && user.Away && !user.Typing {
				return true
			}
		}
		return false
	})
	if len(roster.Users) != 2 {
		t.Fatalf("away user removed from roster: %#v", roster.Users)
	}
	tea := startRoomTestPeer(t, s, Packet{Room: "tea", RoomAction: "create", User: User{Name: "Daniel"}, AddHistory: true})
	tea.packet(t, "welcome")
	tea.packet(t, "history_end")
	tea.send(t, Packet{Type: "list_rooms"})
	rooms := tea.packet(t, "rooms").Rooms
	if len(rooms) != 2 || rooms[0].Name != "lobby" || rooms[0].Online != 2 || rooms[0].Away != 1 || rooms[1].Name != "tea" || !rooms[1].HistoryEnabled {
		t.Fatalf("unexpected directory: %#v", rooms)
	}
	if len(rooms[0].Users) != 0 {
		t.Fatal("directory should not include full rosters")
	}
	tea.send(t, Packet{Type: "room_info", Room: "lobby", RoomID: welcome.RoomID})
	info := tea.packet(t, "room_info").RoomInfo
	if info == nil || len(info.Users) != 2 || info.Users[1].Name != "Daniel" || !info.Users[1].Away {
		t.Fatalf("unexpected room inspection: %#v", info)
	}
	alex.send(t, Packet{Type: "message", Text: "while Daniel is away"})
	got := daniel.wait(t, func(p Packet) bool { return p.Type == "message" && p.Text == "while Daniel is away" })
	if got.Room != "lobby" {
		t.Fatalf("background message came from wrong room: %#v", got)
	}
	s.mu.Lock()
	historyLen := len(s.rooms["lobby"].messages)
	s.mu.Unlock()
	if historyLen != 0 {
		t.Fatalf("no-history room unexpectedly retained %d packets on daemon", historyLen)
	}
	newbie := startRoomTestPeer(t, s, Packet{Room: "lobby", User: User{Name: "Newbie"}})
	newbie.packet(t, "welcome")
	next := newbie.wait(t, func(p Packet) bool { return p.Type == "history_end" || p.Type == "message" })
	if next.Type != "history_end" {
		t.Fatalf("newcomer received a message from before joining: %#v", next)
	}
	daniel.send(t, Packet{Type: "away", Away: false})
	alex.wait(t, func(p Packet) bool {
		if p.Type != "users" || len(p.Users) != 3 {
			return false
		}
		for _, user := range p.Users {
			if user.Name == "Daniel" && !user.Away {
				return true
			}
		}
		return false
	})
}

func TestDirectoryBrowserJoinAndCreateAreDistinct(t *testing.T) {
	s := newServer()
	r := s.room("existing", true)
	for _, hello := range []Packet{
		{Room: "missing", RoomAction: "join"},
		{Room: "existing", RoomAction: "join", RoomID: "stale"},
		{Room: "existing", RoomAction: "create"},
		{Room: "existing", RoomAction: "join", AddHistory: true},
		{Room: "bad!name", RoomAction: "create"},
		{Room: "lobby", RoomAction: "create"},
	} {
		p := startRoomTestPeer(t, s, hello)
		if got := p.packet(t, "room_error"); got.Text == "" {
			t.Fatalf("empty failure for %#v", hello)
		}
	}
	s.mu.Lock()
	if len(s.rooms) != 1 || s.rooms["existing"] != r || !r.historyEnabled {
		t.Error("failed operations modified rooms")
	}
	s.mu.Unlock()
	p := startRoomTestPeer(t, s, Packet{Room: "existing", RoomAction: "join", RoomID: r.id})
	if !p.packet(t, "welcome").AddHistory {
		t.Error("joining existing room did not inherit history")
	}
	p.packet(t, "history_end")
}

func TestDefaultDirectoryIsVirtualAndAwayRosterMonochrome(t *testing.T) {
	s := newServer()
	list := s.listRooms()
	if len(list) != 1 || list[0].Name != "lobby" || list[0].ID != "" || len(s.rooms) != 0 {
		t.Fatalf("empty lobby is not virtual: %#v", list)
	}
	if info := s.inspectRoom("lobby", ""); info == nil || info.Online != 0 {
		t.Fatalf("empty lobby cannot be inspected: %#v", info)
	}
	cfg := defaultConfig()
	cfg.ColorMode = "monochrome"
	m := newModel(cfg, "lobby", false, nil)
	m.width = 60
	m.height = 20
	m.usersOpen = true
	m.onlineUsers = []User{{Name: "Daniel", Away: true}}
	if rows := m.userRows(); len(rows) != 1 || !strings.Contains(rows[0], "*Daniel") {
		t.Fatalf("away marker missing: %#v", rows)
	}
	if got := m.userNameAt(5, 3); got != "Daniel" {
		t.Fatalf("away marker broke roster hit testing: %q", got)
	}
}
