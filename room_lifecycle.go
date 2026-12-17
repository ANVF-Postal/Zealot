package main

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"strings"
	"time"
)

// Ownership uses verified Unix peer credentials where available, with a
// random per-room capability on transports without peer credentials. It is
// never derived from a mutable username. Only an authorized owner gets it.
func newRoomOwnerToken() string { return rand.Text() }
func validOwnerToken(expected, got string) bool {
	return expected != "" && subtle.ConstantTimeCompare([]byte(expected), []byte(got)) == 1
}

func validRoomName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && len(name) <= 64 && cleanRoom(name) == strings.ReplaceAll(name, " ", "_")
}

// Caller holds the server lock. A verified owner UID cannot be bypassed
// with a capability presented by another OS account or unverified transport.
func (room *roomState) claimOwner(uid uint32, uidKnown bool, token string) bool {
	if room.ownerToken == "" {
		room.ownerToken = newRoomOwnerToken()
		room.ownerUID, room.ownerUIDKnown = uid, uidKnown
		return true
	}
	if room.ownerUIDKnown {
		if !uidKnown || room.ownerUID != uid {
			return false
		}
	} else if !validOwnerToken(room.ownerToken, token) {
		return false
	}
	for _, member := range room.clients {
		if member.owner {
			return false
		}
	}
	return true
}

const maxRoomIdleSeconds = 30 * 24 * 60 * 60
const defaultRoomIdleSeconds = 24 * 60 * 60
const maxPersistentRooms = 128

func validateRoomSettings(settings RoomSettings) error {
	if settings.AutoCloseSeconds < 0 || settings.AutoCloseSeconds > maxRoomIdleSeconds {
		return fmt.Errorf("auto-close must be between zero and 30 days")
	}
	if !settings.Persistent && settings.AutoCloseSeconds != 0 {
		return fmt.Errorf("auto-close requires a persistent room")
	}
	return nil
}

// The timer belongs to the room instance and deadline, not its name.
// Joining cancels it, and an old callback cannot delete a recreated room.
func (s *server) cancelRoomIdleLocked(room *roomState) {
	if room.idleTimer != nil {
		room.idleTimer.Stop()
		room.idleTimer = nil
	}
	room.idleDeadline = time.Time{}
}
func (s *server) startRoomIdleLocked(name string, room *roomState) {
	s.cancelRoomIdleLocked(room)
	if !room.settings.Persistent || room.settings.AutoCloseSeconds == 0 || len(room.clients) > 0 {
		return
	}
	delay := time.Duration(room.settings.AutoCloseSeconds) * time.Second
	deadline := time.Now().Add(delay)
	room.idleDeadline = deadline
	room.idleTimer = time.AfterFunc(delay, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.rooms[name] == room && !room.closing && len(room.clients) == 0 && room.idleDeadline.Equal(deadline) {
			s.cancelRoomIdleLocked(room)
			delete(s.rooms, name)
		}
	})
}
func (s *server) persistentRoomCountLocked() int {
	n := 0
	for _, room := range s.rooms {
		if room.settings.Persistent {
			n++
		}
	}
	return n
}
func (s *server) roomControlError(client *serverClient, text string) {
	client.send(Packet{Type: "room_control_error", Text: text})
}
func (s *server) configureRoom(client *serverClient, packet Packet) {
	s.mu.Lock()
	room := s.rooms[client.room]
	if room == nil || room.closing || room.id != packet.RoomID || room.clients[client.id] != client || client.room == "lobby" || !client.owner || client.ephemeral {
		s.mu.Unlock()
		s.roomControlError(client, "Only the room owner can change these settings.")
		return
	}
	if packet.RoomSettings == nil {
		s.mu.Unlock()
		s.roomControlError(client, "Missing room settings.")
		return
	}
	settings := *packet.RoomSettings
	if err := validateRoomSettings(settings); err != nil {
		s.mu.Unlock()
		s.roomControlError(client, err.Error())
		return
	}
	if settings.Persistent && !room.settings.Persistent && s.persistentRoomCountLocked() >= maxPersistentRooms {
		s.mu.Unlock()
		s.roomControlError(client, "The daemon's persistent room limit has been reached.")
		return
	}
	room.settings = settings
	s.cancelRoomIdleLocked(room)
	// Take a member snapshot under the lock; no room-name lookup after unlock.
	members := make([]*serverClient, 0, len(room.clients))
	for _, member := range room.clients {
		members = append(members, member)
	}
	// Settings changes are serialized by the one authorized owner socket.
	// No daemon lock is held while writing to members.
	s.mu.Unlock()
	for _, member := range members {
		member.send(Packet{Type: "room_settings", RoomID: room.id, RoomSettings: &settings})
	}
}
func (s *server) closeRoom(client *serverClient, packet Packet) {
	s.mu.Lock()
	room := s.rooms[client.room]
	if room == nil || room.closing || room.id != packet.RoomID || room.clients[client.id] != client || client.room == "lobby" || client.ephemeral || (!client.owner && !room.settings.AnyoneCanClose) {
		s.mu.Unlock()
		s.roomControlError(client, "You do not have permission to close this room.")
		return
	}
	room.closing = true
	s.cancelRoomIdleLocked(room)
	members := make([]*serverClient, 0, len(room.clients))
	for _, member := range room.clients {
		members = append(members, member)
	}
	s.mu.Unlock()
	// Keep the room in the map until the last handler disconnects. No new join
	// can attach to this instance or recreate its name while it is closing.
	// Bound writes so a non-reading member cannot indefinitely stall closure.
	for _, member := range members {
		if member.conn != nil {
			_ = member.conn.SetWriteDeadline(time.Now().Add(time.Second))
		}
		member.send(Packet{Type: "room_closed", RoomID: room.id, Room: client.room, Text: "The room was closed."})
		if member.conn != nil {
			_ = member.conn.Close()
		}
	}
}
