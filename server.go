package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// -----------------------------------------------------------------------------
// Server
// -----------------------------------------------------------------------------

var messageSequence atomic.Uint64

func nextMessageID() string {
	return fmt.Sprintf("%x-%x", time.Now().UnixNano(), messageSequence.Add(1))
}

type serverClient struct {
	enc       *json.Encoder
	writer    *bufio.Writer
	mu        sync.Mutex
	id        string
	room      string
	user      User
	typing    bool
	whisperTarget string
	ephemeral bool
	away      bool
	conn net.Conn
	owner bool
}

type roomState struct {
	id             string
	messages       []Packet
	clients        map[string]*serverClient
	historyEnabled bool
	settings RoomSettings
	ownerToken string
	ownerUID uint32
	ownerUIDKnown bool
	idleDeadline time.Time
	idleTimer *time.Timer
	closing bool
	polls map[string]*pollState
	pollSequence int
	fx chatFXState
	terminalUntil time.Time // independent, stackable message animation
}

type server struct {
	mu    sync.Mutex
	rooms map[string]*roomState
}

func newServer() *server {
	return &server{rooms: make(map[string]*roomState)}
}

func (s *server) room(name string, historyEnabled bool) *roomState {
	r := &roomState{
		id:             nextMessageID(),
		clients:        make(map[string]*serverClient),
		polls:          make(map[string]*pollState),
		historyEnabled: historyEnabled,
	}
	s.rooms[name] = r
	return r
}

func (s *server) broadcast(
	roomName string,
	packet Packet,
) {
	s.mu.Lock()

	room := s.rooms[roomName]

	var clients []*serverClient

	if room != nil {
		for _, c := range room.clients {
			clients = append(clients, c)
		}
	}

	s.mu.Unlock()

	for _, c := range clients {
		c.send(packet)
	}
}

// broadcastRoster sends a current, alphabetized room roster to every client.
func (s *server) broadcastRoster(roomName string) {
	s.broadcast(roomName, Packet{Type: "users", Room: roomName, Users: s.roomRoster(roomName)})
}

func (c *serverClient) send(packet Packet) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.enc.Encode(packet); err == nil && c.writer != nil {
		_ = c.writer.Flush()
	}
}

func (s *server) systemMessage(
	roomName string,
	text string,
) {
	s.sendSystemMessage(roomName,text,false)
}

func (s *server) chatFXLaunchMessage(roomName,actor,effect string,seconds int){
	s.sendSystemMessage(roomName,formatChatFXLaunch(actor,effect,seconds),true)
}

func (s *server) sendSystemMessage(roomName,text string,launch bool){
	packet := Packet{
		FXLaunchNotice:launch,
		ID:   nextMessageID(),
		Type: "system",
		Room: roomName,
		Text: text,
		Time: time.Now().UTC(),
	}
	s.mu.Lock()
	if room := s.rooms[roomName]; room != nil && room.historyEnabled {
		room.messages = append(room.messages, packet)
	}
	s.mu.Unlock()
	s.broadcast(roomName, packet)
}


 // colorChangeMessage stores the swatch values as data, not inline terminal
 // escape codes, so a client can render them safely and history can replay them.
func (s *server) colorChangeMessage(roomName, name, before, after string) {
	packet := Packet{
		ID: nextMessageID(), Type: "system", Room: roomName,
		Text: fmt.Sprintf("%s changed their color.", name),
		ColorBefore: before, ColorAfter: after, Time: time.Now().UTC(),
	}
	s.mu.Lock()
	if room := s.rooms[roomName]; room != nil && room.historyEnabled {
		room.messages = append(room.messages, packet)
	}
	s.mu.Unlock()
	s.broadcast(roomName, packet)
}

func (s *server) handle(conn net.Conn) {
	defer conn.Close()

	decoder := json.NewDecoder(
		bufio.NewReader(conn),
	)

	writer := bufio.NewWriterSize(conn, 64*1024)
	encoder := json.NewEncoder(writer)

	var hello Packet

	if err := decoder.Decode(&hello); err != nil {
		return
	}

	if hello.Type != "hello" {
		return
	}

	roomName := cleanRoom(hello.Room)

	if roomName == "" {
		roomName = "lobby"
	}

	user := hello.User
	// Presence is set by this connection, not by handshake-supplied User fields.
	user.Typing = false
	user.Away = false

	if strings.TrimSpace(user.Name) == "" {
		user.Name = "Anonymous"
	}

	client := &serverClient{
		enc:    encoder,
		writer: writer,
		id: fmt.Sprintf(
			"%d-%p",
			time.Now().UnixNano(),
			conn,
		),
		room:      roomName,
		user:      user,
		ephemeral: hello.Ephemeral,
		conn: conn,
	}

	uid, uidKnown := roomPeerUID(conn)
	s.mu.Lock()
	room, exists := s.rooms[roomName]
	// Browser operations are intentionally stricter than legacy CLI joins.
	// An absent or recreated room must not silently become a new room with
	// a different history policy.
	if err := validateRoomAction(hello, roomName, room, exists); err != nil {
		s.mu.Unlock()
		_ = encoder.Encode(Packet{Type: "room_error", Text: err.Error()})
		_ = writer.Flush()
		return
	}
	// --add-history only establishes policy when creating a room. A normal
	// join always inherits the existing room's policy; it must not need to
	// repeat the creation flag. Passing the flag to an existing room is
	// rejected so nobody can use it to alter that room's history setting.
	if exists && hello.AddHistory {
		existingPolicy := "disabled"
		if room.historyEnabled {
			existingPolicy = "enabled"
		}
		_ = encoder.Encode(Packet{
			Type: "history_mismatch",
			Text: fmt.Sprintf("This room already exists with history %s. Remove the --add-history flag and relaunch to join it.", existingPolicy),
		})
		_ = writer.Flush()
		s.mu.Unlock()
		return
	}
	if !exists && hello.RoomSettings != nil && hello.RoomSettings.Persistent && s.persistentRoomCountLocked() >= maxPersistentRooms {
		s.mu.Unlock()
		_ = encoder.Encode(Packet{Type:"room_error",Text:"The daemon's persistent room limit has been reached."})
		_ = writer.Flush()
		return
	}
	if !exists {
		room = s.room(roomName, hello.AddHistory)
		if hello.RoomSettings != nil {
			room.settings = *hello.RoomSettings
		}
	}
	if roomName != "lobby" && !client.ephemeral {
		client.owner = room.claimOwner(uid, uidKnown, hello.RoomOwnerToken)
	}
	var ownerToken string
	if client.owner {
		ownerToken = room.ownerToken
	}
	s.cancelRoomIdleLocked(room)
	settings := room.settings

	user.Name = uniqueUserName(room, user.Name)
	client.user = user
	room.clients[client.id] = client
	historyEnabled := room.historyEnabled
	// Poll snapshots are tailored to this client's vote. Active polls are
	// also introduced to new arrivals when public history is disabled.
	history := s.personalizePollHistory(room, user.Name, roomName)

	// Hold this client's write lock before releasing the server lock. Any
	// concurrent broadcast will wait behind the welcome/history sequence,
	// while other rooms remain free to proceed.
	client.mu.Lock()
	s.mu.Unlock()

	writeErr := client.enc.Encode(Packet{
		Type:       "welcome",
		RoomBrowser: true,
		RoomLifecycle: true,
		RoomOwnerToken: ownerToken,
		RoomSettings: &settings,
		RoomID: room.id,
		Room:       roomName,
		User:       client.user,
		AddHistory: historyEnabled,
	})
	if writeErr == nil {
		for _, message := range history {
			if writeErr = client.enc.Encode(message); writeErr != nil {
				break
			}
		}
	}
	if writeErr == nil && historyEnabled {
		writeErr = client.enc.Encode(Packet{
			Type: "system",
			Room: roomName,
			Text: "History is enabled for this room.",
			Time: time.Now().UTC(),
		})
	}
	if writeErr == nil {
		// A joining user receives the current room-wide effect without
		// replaying old effect commands or animation frames.
		s.mu.Lock()
		fx := room.fx
		terminalUntil := room.terminalUntil
		s.mu.Unlock()
		if fx.name != "" && (fx.until.IsZero() || fx.until.After(time.Now())) {
			writeErr = client.enc.Encode(Packet{Type:"fx_state", Room:roomName, FX:fx.name, FXUntil:fx.until})
		}
		if writeErr==nil && !terminalUntil.IsZero() {
			if terminalUntil.After(time.Now()) {
				writeErr=client.enc.Encode(Packet{Type:"fx_terminal_state",Room:roomName,FXUntil:terminalUntil})
			}
		}
	}
	if writeErr == nil {
		// Mark the end of replay so history does not trigger notifications.
		writeErr = client.enc.Encode(Packet{Type: "history_end"})
	}

	if writeErr == nil {
		s.mu.Lock()
		onlineCount := len(room.clients)
		s.mu.Unlock()

		writeErr = client.enc.Encode(Packet{
			Type: "online",
			Text: strconv.Itoa(onlineCount),
		})
	}
	if writeErr == nil {
		// History is a replay burst. Flush it as a buffered stream rather than
		// issuing one socket write for every JSON packet.
		writeErr = client.writer.Flush()
	}

	client.mu.Unlock()
	if writeErr != nil {
		s.removeClient(client)
		return
	}

	// Broadcast the authoritative room state so clients already in the room
	// receive the same daemon-controlled setting as the newly joined client.
	s.broadcast(roomName, Packet{
		Type:       "history_state",
		Room:       roomName,
		AddHistory: historyEnabled,
	})

	if !client.ephemeral {
		s.systemMessage(
			roomName,
			fmt.Sprintf("%s joined the room.", user.Name),
		)
	}
	s.mu.Lock()
	onlineCount := len(room.clients)
	s.mu.Unlock()

	s.broadcast(roomName, Packet{
		Type: "online",
		Text: strconv.Itoa(onlineCount),
	})
	s.broadcastRoster(roomName)

	for {
		var packet Packet

		if err := decoder.Decode(&packet); err != nil {
			s.removeClient(client)
			return
		}

		s.mu.Lock()
		closing := room.closing
		s.mu.Unlock()
		if closing {
			continue
		}
		switch packet.Type {
		case "room_settings":
			s.configureRoom(client, packet)
		case "room_close":
			s.closeRoom(client, packet)
		case "list_rooms":
			client.send(Packet{Type: "rooms", Rooms: s.listRooms()})
		case "room_info":
			info := s.inspectRoom(packet.Room, packet.RoomID)
			if info == nil {
				client.send(Packet{Type: "room_error", Room: packet.Room, Text: "This room no longer exists."})
				continue
			}
			client.send(Packet{Type: "room_info", Room: info.Name, RoomInfo: info})
		case "away":
			s.setRoomAway(client, packet.Away)
		case "fx_terminal_start":
			if packet.FXSeconds<0 || packet.FXSeconds>chatFXMaxSeconds {
				client.send(Packet{Type:"system",Room:roomName,Text:"Invalid terminal effect duration.",Time:time.Now().UTC()})
				continue
			}
			until:=terminalForever
			if packet.FXSeconds>0 {until=time.Now().Add(time.Duration(packet.FXSeconds)*time.Second)}
			s.mu.Lock()
			if current:=s.rooms[roomName];current!=nil {current.terminalUntil=until}
			s.mu.Unlock()
			s.broadcast(roomName,Packet{Type:"fx_terminal_state",Room:roomName,FXUntil:until})
			s.chatFXLaunchMessage(roomName,client.user.Name,"terminal",packet.FXSeconds)
		case "fx_terminal_stop":
			s.mu.Lock()
			if current:=s.rooms[roomName];current!=nil {current.terminalUntil=time.Time{}}
			s.mu.Unlock()
			s.broadcast(roomName,Packet{Type:"fx_terminal_state",Room:roomName})
			s.systemMessage(roomName,client.user.Name+" stopped terminal typing.")
		case "fx_start":
			if (packet.FX != "rain" && packet.FX != "snow" && packet.FX != "blizzard" && packet.FX != "embers" && packet.FX != "fire" && packet.FX != "matrix" && packet.FX != "confetti" && packet.FX != "fireworks" && packet.FX != "static" && packet.FX != "glitch" && packet.FX != "interrogation" && packet.FX != "bubbles" && packet.FX != "aquarium") ||
				packet.FXSeconds < 0 || packet.FXSeconds > chatFXMaxSeconds {
				client.send(Packet{Type:"system", Room:roomName, Text:"Invalid ChatFX request.", Time:time.Now().UTC()})
				continue
			}
			seconds := packet.FXSeconds
			// Celebrations may never run forever, even if a client sends zero.
			if (packet.FX == "confetti" || packet.FX == "fireworks") && seconds == 0 {
				seconds = chatFXConfettiDefaultSeconds
			}
			until := time.Time{}
			if seconds > 0 { until = time.Now().Add(time.Duration(seconds)*time.Second) }
			s.mu.Lock()
			if current := s.rooms[roomName]; current != nil {
				current.fx = chatFXState{name:packet.FX, until:until}
			}
			s.mu.Unlock()
			s.broadcast(roomName, Packet{Type:"fx_state", Room:roomName, FX:packet.FX, FXUntil:until})
			s.chatFXLaunchMessage(roomName,client.user.Name,packet.FX,seconds)
		case "fx_stop":
			s.mu.Lock()
			hadTerminal:=false
			if current := s.rooms[roomName]; current != nil {
				current.fx = chatFXState{}
				hadTerminal=!current.terminalUntil.IsZero()
				current.terminalUntil=time.Time{}
			}
			s.mu.Unlock()
			s.broadcast(roomName, Packet{Type:"fx_state", Room:roomName})
			if hadTerminal {
				s.broadcast(roomName, Packet{Type:"fx_terminal_state", Room:roomName})
			}
			s.systemMessage(roomName, client.user.Name+" stopped the room effects.")
		case "theme_share":
			s.shareTheme(roomName, client, packet.Theme)
		case "poll_create":
			s.createPoll(roomName, client, packet.Text, false)
		case "multipoll_create":
			s.createPoll(roomName, client, packet.Text, true)
		case "poll_vote":
			s.votePoll(roomName, client, packet.Poll)
		case "poll_close":
			s.closePoll(roomName, client, packet.Text)

		case "coinflip":
			result, err := newCoinflipResult(roomName, client.user)
			if err != nil {
				client.send(Packet{Type: "system", Room: roomName, Text: "Coin flip failed: could not obtain secure randomness.", Time: time.Now().UTC()})
				continue
			}
			s.broadcastGameResult(roomName, client, result)

		case "random":
			result, err := newRandomResult(roomName, client.user, packet.Text)
			if err != nil {
				client.send(Packet{Type: "system", Room: roomName, Text: err.Error(), Time: time.Now().UTC()})
				continue
			}
			s.broadcastGameResult(roomName, client, result)


		case "roll":
			result, err := newRollResult(roomName, client.user, packet.Text)
			if err != nil {
				client.send(Packet{Type: "system", Room: roomName, Text: err.Error(), Time: time.Now().UTC()})
				continue
			}
			s.broadcastGameResult(roomName, client, result)

		case "whisper_typing":
			s.setWhisperTyping(roomName, client, packet.WhisperTo, packet.Typing && !client.away)

		case "whisper":
			s.setWhisperTyping(roomName, client, "", false)
			if err := s.sendWhisper(roomName, client, packet.WhisperTo, packet.Text, packet.ReplyTo); err != nil {
				client.send(Packet{Type: "system", Room: roomName, Text: err.Error(), Time: time.Now().UTC()})
			}
			// No broadcast, history, roster update, or public typing event.

		case "fortune":
			target, valid := s.resolveFortuneTarget(roomName, packet.Text)
			if !valid {
				client.send(Packet{Type: "system", Room: roomName, Text: "Usage: /fortune [@user] (user must be online in this room)", Time: time.Now().UTC()})
				continue
			}
			result, err := newFortuneResult(roomName, client.user, target)
			if err != nil {
				client.send(Packet{Type: "system", Room: roomName, Text: err.Error(), Time: time.Now().UTC()})
				continue
			}
			s.broadcastGameResult(roomName, client, result)


		case "letter":
			// Letters are one-shot, multiline messages sent by stdin/pipes.
			// Unlike regular chat, their whitespace and line breaks are meaningful,
			// and they are deliberately not added to room history.
			text := strings.TrimRight(packet.Text, "\r\n")
			if strings.TrimSpace(text) == "" {
				continue
			}
			if len([]rune(text)) > 100000 {
				runes := []rune(text)
				text = string(runes[:100000])
			}
			s.broadcast(roomName, Packet{
				ID:   nextMessageID(),
				Type: "letter",
				Room: roomName,
				User: user,
				Text: text,
				Time: time.Now().UTC(),
			})
			// Confirm delivery to the one-shot sender. Without this handshake,
			// the CLI can close immediately after writing and cannot distinguish
			// successful delivery from an older daemon that ignores "letter".
			client.send(Packet{Type: "letter_ack", Room: roomName})

		case "message":
			text := strings.TrimSpace(packet.Text)

			if text == "" {
				continue
			}

			// The daemon enforces the special type and the corresponding
			// limit. Other chat messages retain the original 4,000-rune cap.
			longMessage := packet.Long && !packet.Spoiler
			spoilerMessage := packet.Spoiler && !packet.Long
			limit := maxMessage
			if longMessage {
				limit = maxLongMessage
			}
			if len([]rune(text)) > limit {
				if !longMessage && !spoilerMessage {
					// Preserve ordinary chat's existing truncation policy.
					text = string([]rune(text)[:limit])
				} else {
					client.send(Packet{Type: "system", Room: roomName, Text: "Message exceeds its allowed length.", Time: time.Now().UTC()})
					continue
				}
			}

			message := Packet{
				ID:          nextMessageID(),
				ReplyTo:     packet.ReplyTo,
				Type:        "message",
				Room:        roomName,
				User:        user,
				Text:        text,
				Time:        time.Now().UTC(),
				Rainbow:      packet.Rainbow,
				RainbowPhase: packet.RainbowPhase,
				XKeyscore:    packet.XKeyscore,
				Long:         longMessage,
				Spoiler:      spoilerMessage,
			}
			if longMessage || spoilerMessage {
				// Prevent visual-effect flags from overriding the special
				// message's hidden/interactive presentation.
				message.Rainbow = false
				message.XKeyscore = 0
			}

			s.mu.Lock()

			room := s.rooms[roomName]
			if room != nil {
				roomUsernames := make([]string, 0, len(room.clients))
				for _, connected := range room.clients {
					roomUsernames = append(roomUsernames, connected.user.Name)
				}
				message.Mentions = extractMentionNames(text, roomUsernames)
			}
			if room != nil && room.historyEnabled {
				room.messages = append(room.messages, message)
			}

			client.typing = false

			s.mu.Unlock()

			s.broadcast(roomName, message)

			s.broadcast(roomName, Packet{
				Type:   "typing",
				Room:   roomName,
				User:   user,
				Typing: false,
			})
			s.broadcastRoster(roomName)

		case "rename":
			s.setWhisperTyping(roomName, client, "", false)
			requested := strings.TrimSpace(packet.User.Name)
			if requested == "" || len([]rune(requested)) > 32 || strings.ContainsAny(requested, "\r\n\t") {
				client.send(Packet{Type: "system", Room: roomName, Text: "Usage: /rename name (1–32 characters).", Time: time.Now().UTC()})
				continue
			}
			oldName := client.user.Name
			s.mu.Lock()
			room := s.rooms[roomName]
			if room != nil {
				delete(room.clients, client.id)
			}
			if room != nil {
				requested = uniqueUserName(room, requested)
				room.clients[client.id] = client
			}
			// Carry the existing vote across a rename. Otherwise a user
			// could change their name and count twice in the same poll.
			var changedPolls []string
			if room != nil {
				for _, poll := range room.polls {
					if choice, voted := poll.votes[strings.ToLower(oldName)]; voted {
						delete(poll.votes, strings.ToLower(oldName))
						poll.votes[strings.ToLower(requested)] = choice
						poll.version++
						changedPolls = append(changedPolls, poll.id)
					}
					if poll.creatorID == client.id {
						poll.creator = requested
					}
				}
			}
			// Clear any typing state under the old name before changing identity.
			wasTyping := client.typing
			client.typing = false
			client.user.Name = requested
			user = client.user
			s.mu.Unlock()
			if wasTyping {
				s.broadcast(roomName, Packet{Type: "typing", Room: roomName, User: User{Name: oldName}, Typing: false})
			}
			s.systemMessage(roomName, fmt.Sprintf("%s is now %s", oldName, requested))
			client.send(Packet{Type: "identity", Room: roomName, User: client.user})
			s.broadcastRoster(roomName)
			for _, id := range changedPolls {
				s.notifyPoll(roomName, id)
			}

		case "color":
			color, valid := normalizeUserColor(packet.User.Color)
			if !valid {
				client.send(Packet{Type: "system", Room: roomName, Text: "Usage: /color [#]RRGGBB (or an ANSI color number 0–255).", Time: time.Now().UTC()})
				continue
			}
			s.mu.Lock()
			oldColor := client.user.Color
			client.user.Color = color
			user = client.user
			s.mu.Unlock()
			client.send(Packet{Type: "identity", Room: roomName, User: client.user})
			s.colorChangeMessage(roomName, user.Name, oldColor, color)
			s.broadcastRoster(roomName)

		case "me":
			text := strings.TrimSpace(packet.Text)
			if text == "" {
				continue
			}
			if len([]rune(text)) > maxMessage {
				text = string([]rune(text)[:maxMessage])
			}
			action := Packet{ID: nextMessageID(), ReplyTo: packet.ReplyTo, Type: "me", Room: roomName, User: user, Text: text, Time: time.Now().UTC()}
			s.mu.Lock()
			room := s.rooms[roomName]
			if room != nil && room.historyEnabled {
				room.messages = append(room.messages, action)
			}
			client.typing = false
			s.mu.Unlock()
			s.broadcast(roomName, action)
			s.broadcast(roomName, Packet{Type: "typing", Room: roomName, User: user, Typing: false})
			s.broadcastRoster(roomName)

		case "typing":
			typing := packet.Typing && !client.away

			s.mu.Lock()
			client.typing = typing
			s.mu.Unlock()

			s.broadcast(roomName, Packet{
				Type:   "typing",
				Room:   roomName,
				User:   user,
				Typing: typing,
			})
			s.broadcastRoster(roomName)

		case "who":
			// Return a structured roster snapshot only to the requesting client.
			client.send(Packet{Type: "users", Room: roomName, Users: s.roomRoster(roomName)})

		case "history_status":
			s.mu.Lock()
			room := s.rooms[roomName]
			enabled := room != nil && room.historyEnabled
			s.mu.Unlock()
			status := "History is disabled for this room."
			if enabled {
				status = "History is enabled for this room (in memory while the room remains active)."
			}
			client.send(Packet{Type: "system", Room: roomName, Text: status, Time: time.Now().UTC()})
		}
	}
}

func (s *server) removeClient(
	client *serverClient,
) {
	// Notify a private recipient before the sender leaves the room.
	s.setWhisperTyping(client.room, client, "", false)
	s.mu.Lock()

	room := s.rooms[client.room]

	if room == nil || room.clients[client.id] != client {
		s.mu.Unlock()
		return
	}

	delete(room.clients, client.id)

	remaining := len(room.clients)

	closing := room.closing
	if remaining == 0 {
		if closing || !room.settings.Persistent || client.room == "lobby" {
			s.cancelRoomIdleLocked(room)
			delete(s.rooms, client.room)
		} else {
			s.startRoomIdleLocked(client.room, room)
		}
	}

	s.mu.Unlock()

	if remaining > 0 && !closing {
		if client.typing {
			s.broadcast(client.room, Packet{
				Type:   "typing",
				Room:   client.room,
				User:   client.user,
				Typing: false,
			})
		}

		if !client.ephemeral {
			s.systemMessage(
				client.room,
				fmt.Sprintf("%s left the room.", client.user.Name),
			)
		}
		s.mu.Lock()
		room := s.rooms[client.room]
		onlineCount := 0
		if room != nil {
			onlineCount = len(room.clients)
		}
		s.mu.Unlock()

		s.broadcast(client.room, Packet{
			Type: "online",
			Text: strconv.Itoa(onlineCount),
		})
		s.broadcastRoster(client.room)

	}
}

// uniqueUserName preserves the requested name when available, otherwise adding
// the first free numeric suffix (Name2, Name3, ...). Name matching is
// case-insensitive so visually identical names cannot collide by case alone.
func uniqueUserName(room *roomState, requested string) string {
	base := strings.TrimSpace(requested)
	if base == "" {
		base = "Anonymous"
	}

	used := make(map[string]struct{}, len(room.clients))
	for _, client := range room.clients {
		used[strings.ToLower(client.user.Name)] = struct{}{}
	}
	if _, exists := used[strings.ToLower(base)]; !exists {
		return base
	}

	for suffix := 2; ; suffix++ {
		candidate := fmt.Sprintf("%s%d", base, suffix)
		if _, exists := used[strings.ToLower(candidate)]; !exists {
			return candidate
		}
	}
}

func listenUnixSocket() (net.Listener, error) {
	listener, err := net.Listen("unix", socketPath)
	if err == nil {
		return listener, nil
	}
	if !errors.Is(err, syscall.EADDRINUSE) {
		return nil, err
	}

	// A live daemon owns this socket. Never unlink it: doing so would leave
	// existing clients attached to an orphaned listener and split new users
	// into a second server instance.
	for i := 0; i < 10; i++ {
		conn, dialErr := net.DialTimeout("unix", socketPath, 150*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			return nil, fmt.Errorf("Zealot daemon is already running")
		}
		time.Sleep(25 * time.Millisecond)
	}

	info, statErr := os.Lstat(socketPath)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return net.Listen("unix", socketPath)
		}
		return nil, statErr
	}
	if info.Mode()&os.ModeSocket == 0 {
		return nil, fmt.Errorf("%s exists and is not a Unix socket", socketPath)
	}
	if err := os.Remove(socketPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return net.Listen("unix", socketPath)
}

func runServer() error {
	listener, err := listenUnixSocket()
	if err != nil {
		return err
	}
	socketInfo, err := os.Lstat(socketPath)
	if err != nil {
		_ = listener.Close()
		return err
	}

	defer func() {
		_ = listener.Close()
		// Only remove the socket this daemon created; never unlink a path that
		// another process may have replaced during shutdown.
		if currentInfo, statErr := os.Lstat(socketPath); statErr == nil && os.SameFile(socketInfo, currentInfo) {
			_ = os.Remove(socketPath)
		}
	}()

	// Local Unix socket only.
	//
	// No TCP socket is opened, so Zealot does not listen on the LAN.
	if err := os.Chmod(socketPath, 0666); err != nil {
		return err
	}

	s := newServer()

	unixListener, ok := listener.(*net.UnixListener)

	if !ok {
		return fmt.Errorf("unexpected listener type")
	}

	for {
		if err := unixListener.SetDeadline(
			time.Now().Add(1 * time.Second),
		); err != nil {
			return err
		}

		conn, err := unixListener.Accept()

		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				s.mu.Lock()
				empty := len(s.rooms) == 0
				s.mu.Unlock()

				if empty {
					return nil
				}

				continue
			}

			return err
		}

		go s.handle(conn)
	}
}

func cleanRoom(room string) string {
	room = strings.TrimSpace(room)

	if len(room) > 64 {
		room = room[:64]
	}

	var b strings.Builder

	for _, r := range room {
		if r == ' ' {
			b.WriteByte('_')
			continue
		}
		if (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' ||
			r == '_' {
			b.WriteRune(r)
		}
	}

	return b.String()
}
