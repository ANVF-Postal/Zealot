package main

import (
	"fmt"
	"sort"
	"strings"
)

// roomRosterLocked copies presence from connected sockets. Callers must hold
// s.mu. A background membership is still connected and receives messages.
func roomRosterLocked(room *roomState) []User {
	users := make([]User, 0)
	if room != nil {
		for _, client := range room.clients {
			user := client.user
			user.Away = client.away
			user.Typing = client.typing && !client.away
			users = append(users, user)
		}
	}
	sort.Slice(users, func(i, j int) bool {
		return strings.ToLower(users[i].Name) < strings.ToLower(users[j].Name)
	})
	return users
}

func (s *server) roomRoster(name string) []User {
	s.mu.Lock()
	defer s.mu.Unlock()
	return roomRosterLocked(s.rooms[name])
}

func roomInfoLocked(name string, room *roomState, includeUsers bool) RoomInfo {
	info := RoomInfo{Name: name}
	if room != nil {
		info.ID = room.id
		info.HistoryEnabled = room.historyEnabled
		info.Settings = room.settings
		if !room.idleDeadline.IsZero() {
			deadline := room.idleDeadline
			info.IdleDeadline = &deadline
		}
		info.Online = len(room.clients)
		for _, member := range room.clients {
			if member.away {
				info.Away++
			}
		}
	}
	if includeUsers {
		info.Users = roomRosterLocked(room)
	}
	return info
}

// listRooms snapshots metadata only, not messages or rosters. The empty
// default room is a virtual navigation destination, not a persistent room.
func (s *server) listRooms() []RoomInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	rooms := make([]RoomInfo, 0, len(s.rooms)+1)
	rooms = append(rooms, roomInfoLocked("lobby", s.rooms["lobby"], false))
	for name, room := range s.rooms {
		if name != "lobby" && !room.closing {
			rooms = append(rooms, roomInfoLocked(name, room, false))
		}
	}
	sort.Slice(rooms[1:], func(i, j int) bool {
		a, b := rooms[i+1].Name, rooms[j+1].Name
		if strings.EqualFold(a, b) {
			return a < b
		}
		return strings.ToLower(a) < strings.ToLower(b)
	})
	return rooms
}

func (s *server) inspectRoom(name, id string) *RoomInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.rooms[name]
	if room == nil && (name != "lobby" || id != "") {
		return nil
	}
	if room != nil && (room.closing || id != "" && room.id != id) {
		return nil
	}
	info := roomInfoLocked(name, room, true)
	return &info
}

// validateRoomAction is called with the server lock held. The original CLI
// hello (no action) remains join-or-create and retains its history rules.
func validateRoomAction(hello Packet, name string, room *roomState, exists bool) error {
	if room != nil && room.closing {
		return fmt.Errorf("this room is closing")
	}
	if hello.RoomSettings != nil {
		if hello.RoomAction != "create" || name == "lobby" || hello.Ephemeral {
			return fmt.Errorf("room settings are only accepted when creating a room")
		}
		if err := validateRoomSettings(*hello.RoomSettings); err != nil {
			return err
		}
	}
	switch hello.RoomAction {
	case "":
		return nil
	case "join":
		if hello.AddHistory {
			return fmt.Errorf("joining a room cannot change its history policy")
		}
		if !exists {
			// The non-persistent default room can always be entered.
			if name == "lobby" && hello.RoomID == "" {
				return nil
			}
			return fmt.Errorf("this room no longer exists")
		}
		if hello.RoomID != "" && room.id != hello.RoomID {
			return fmt.Errorf("this room has been recreated; refresh the room list")
		}
	case "create":
		if !validRoomName(hello.Room) || name == "" || name == "lobby" {
			return fmt.Errorf("choose a valid, non-default room name")
		}
		if exists {
			return fmt.Errorf("a room with this name already exists")
		}
	default:
		return fmt.Errorf("unknown room operation")
	}
	return nil
}

// setRoomAway changes presence without removing membership or changing the
// existing history policy. It clears typing (including private typing) when
// the user leaves the foreground. All normal broadcasts still reach them.
func (s *server) setRoomAway(client *serverClient, away bool) {
	s.mu.Lock()
	room := s.rooms[client.room]
	if client.ephemeral || room == nil || room.clients[client.id] != client || client.away == away {
		s.mu.Unlock()
		return
	}
	client.away = away
	s.mu.Unlock()

	if away {
		s.setWhisperTyping(client.room, client, "", false)
	}
	s.broadcastRoster(client.room)
}
