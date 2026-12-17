package main

import (
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// applyRoomNetwork is shared by the foreground and parked memberships. Only
// the active room may cause terminal bells, animations or viewport work.
func (m *model) applyRoomNetwork(msg tea.Msg, foreground bool) tea.Cmd {
	if batch, ok := msg.(historyBatchReceivedMsg); ok {
		// Replay ordinary history in batches; room FX is state, not chat.
		var messages []Packet
		for _, packet := range batch.Packets {
			if packet.Type == "fx_state" || packet.Type == "fx_terminal_state" {
				m.receiveChatFX(packet)
			} else {
				messages = append(messages, packet)
			}
		}
		m.appendMessages(messages)
		if batch.Complete {
			if !foreground {
				m.notificationsReady = true
				return nil
			}
			return tea.Batch(roomReadyCmd(m.client, 750*time.Millisecond), m.ensureChatFXTick())
		}
		return nil
	}

	if received, ok := msg.(messageReceivedMsg); ok {
		packet := Packet(received)
		var unreadCmd tea.Cmd
		if foreground && m.scroll > 0 && (packet.Type == "message" || packet.Type == "whisper_result" || packet.Type == "me") {
			unreadCmd = m.markUnreadBelow()
		}

		switch packet.Type {
		case "rooms":
			if foreground && m.roomsOpen {
				m.updateRoomDirectory(packet.Rooms)
				return m.scheduleRoomRefresh()
			}
		case "room_info":
			if foreground && m.roomsOpen && packet.RoomInfo != nil {
				if selected, ok := m.selectedRoom(); ok && selected.Name == packet.RoomInfo.Name && selected.ID == packet.RoomInfo.ID {
					m.roomDetails = packet.RoomInfo
					m.clampRoomBrowser()
				}
			}
		case "room_error":
			if foreground && m.roomsOpen {
				if selected, ok := m.selectedRoom(); ok && packet.Room == selected.Name {
					m.roomJoinError = packet.Text
				}
			}
		case "online":
			count, err := strconv.Atoi(packet.Text)
			if err == nil {
				m.onlineCount = count
			}

		case "users":
			// Roster broadcasts keep this snapshot current for both the online
			// panel and the /who command. They are not chat messages themselves.
			m.onlineUsers = append([]User(nil), packet.Users...)
			sort.Slice(m.onlineUsers, func(i, j int) bool {
				return strings.ToLower(m.onlineUsers[i].Name) < strings.ToLower(m.onlineUsers[j].Name)
			})
			if foreground {
				m.clampUsersScroll()
				m.refreshMentionUsernames()
			}

		case "poll_result":
			m.applyPollSnapshot(packet)

		case "fx_state", "fx_terminal_state":
			m.receiveChatFX(packet)
			if m.fxSalt == 0 {
				m.fxSalt = uint64(time.Now().UnixNano())
			}

		case "message", "system", "me", "letter", "coinflip_result", "random_result", "roll_result", "fortune_result", "whisper_result", "theme_result":
			m.appendMessage(packet)
			if foreground {
				m.terminalTrackMessage(packet)
			}
			if foreground && (packet.Type == "message" || packet.Type == "whisper_result") && packet.User.Name != m.user.Name {
				if m.userActivity == nil {
					m.userActivity = make(map[string]int)
				}
				m.userActivity[packet.User.Name] = 6
			}

		case "identity":
			oldName := m.user.Name
			if packet.User.Name != "" {
				m.user.Name = packet.User.Name
			}
			if packet.User.Color != "" {
				m.user.Color = packet.User.Color
			}
			if oldName != m.user.Name {
				m.refreshMentionUsernames()
			}
			if oldName != m.user.Name && m.renderCacheValid {
				m.rebuildMessageCache()
			}

		case "welcome":
			// The server may have appended a numeric suffix to avoid a duplicate
			// username. Use that canonical identity for outgoing messages and
			// notification filtering.
			oldName := m.user.Name
			if packet.User.Name != "" {
				m.user = packet.User
			}
			if oldName != m.user.Name {
				m.refreshMentionUsernames()
			}
			if oldName != m.user.Name && m.renderCacheValid {
				m.rebuildMessageCache()
			}
			m.historyEnabled = packet.AddHistory

		case "room_settings":
			if packet.RoomSettings != nil && m.client != nil && packet.RoomID == m.client.initialPacket.RoomID {
				m.roomSettings = *packet.RoomSettings
				if foreground {
					m.roomControlStatus = "Settings updated."
					if m.roomControlView && !m.canManageRoom() {
						m.closeRoomControl()
					}
				}
			}
		case "room_control_error":
			if foreground {
				m.roomControlStatus = packet.Text
			}
		case "history_state":
			m.historyEnabled = packet.AddHistory

		case "whisper_typing":
			key := packet.User.Name
			if packet.Typing {
				if m.privateTyping == nil {
					m.privateTyping = make(map[string]User)
				}
				if _, exists := m.privateTyping[key]; !exists {
					m.privateTypingOrder = append(m.privateTypingOrder, key)
				}
				m.privateTyping[key] = packet.User
			} else {
				delete(m.privateTyping, key)
				for i, name := range m.privateTypingOrder {
					if name == key {
						m.privateTypingOrder = append(m.privateTypingOrder[:i], m.privateTypingOrder[i+1:]...)
						break
					}
				}
			}

		case "typing":
			key := packet.User.Name

			if packet.Typing {
				if _, exists := m.typing[key]; !exists {
					m.typingOrder = append(m.typingOrder, key)
				}
				m.typing[key] = packet.User
			} else {
				delete(m.typing, key)

				for i, name := range m.typingOrder {
					if name == key {
						m.typingOrder = append(m.typingOrder[:i], m.typingOrder[i+1:]...)
						break
					}
				}
			}

		case "history_end":
			// Give the terminal a short settling period after the initial
			// history replay before enabling notifications.
			if !foreground {
				m.notificationsReady = true
				return nil
			}
			return tea.Batch(roomReadyCmd(m.client, 750*time.Millisecond), m.ensureChatFXTick())
		}

		if !foreground {
			return nil
		}
		var commands []tea.Cmd
		commands = append(commands, unreadCmd)
		if packet.Type == "users" {
			if animationCmd := m.startUsersAnimation(); animationCmd != nil {
				commands = append(commands, animationCmd)
			}
		}
		if packet.Type == "message" && packet.User.Name != m.user.Name {
			if animationCmd := m.startUsersAnimation(); animationCmd != nil {
				commands = append(commands, animationCmd)
			}
		}
		if m.notificationsReady && m.shouldRingBell(packet) {
			commands = append(commands, terminalBellCmd())
		}
		if fxCmd := m.ensureChatFXTick(); fxCmd != nil {
			commands = append(commands, fxCmd)
		}
		return tea.Batch(commands...)
	}

	return nil
}
