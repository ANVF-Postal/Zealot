package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func yesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}
func onOff(b bool) string {
	if b {
		return "[ On ]"
	}
	return "[ Off ]"
}
func roomDurationLabel(seconds int) string {
	if seconds <= 0 {
		return "0s"
	}
	if seconds >= 86400 {
		return fmt.Sprintf("%dd %dh", seconds/86400, (seconds%86400)/3600)
	}
	if seconds >= 3600 {
		return fmt.Sprintf("%dh %dm", seconds/3600, (seconds%3600)/60)
	}
	if seconds >= 60 {
		return fmt.Sprintf("%dm %ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%ds", seconds)
}
func autoCloseLabel(settings RoomSettings) string {
	if !settings.Persistent {
		return "Unavailable"
	}
	if settings.AutoCloseSeconds == 0 {
		return "[ Never ]"
	}
	return "[ " + roomDurationLabel(settings.AutoCloseSeconds) + " ]"
}
func togglePersistence(settings *RoomSettings) {
	settings.Persistent = !settings.Persistent
	if settings.Persistent {
		settings.AutoCloseSeconds = defaultRoomIdleSeconds
	} else {
		settings.AutoCloseSeconds = 0
	}
}
func cycleAutoClose(settings *RoomSettings) {
	if !settings.Persistent {
		return
	}
	for _, seconds := range []int{3600, defaultRoomIdleSeconds, 7 * 86400, maxRoomIdleSeconds} {
		if seconds > settings.AutoCloseSeconds {
			settings.AutoCloseSeconds = seconds
			return
		}
	}
	settings.AutoCloseSeconds = 0
}
func (m model) canManageRoom() bool {
	return m.connected && m.room != "lobby" && m.client != nil && m.client.initialPacket.RoomLifecycle && (m.roomOwner || m.roomSettings.AnyoneCanClose)
}
func (m *model) openRoomControl() {
	if !m.canManageRoom() {
		return
	}
	m.roomControlView = true
	m.roomControlSelected = 0
	m.roomCloseConfirm = false
	m.roomControlStatus = ""
}
func (m *model) closeRoomControl() {
	m.roomControlView = false
	m.roomCloseConfirm = false
	m.roomControlStatus = ""
}
func (m model) roomControlRows() []string {
	rows := []string{m.styles.accent.Render("[Back]  ROOM SETTINGS")}
	if m.roomOwner {
		rows = append(rows,
			"Persistent: "+onOff(m.roomSettings.Persistent),
			"Auto-close: "+autoCloseLabel(m.roomSettings),
			"Anyone can close: "+onOff(m.roomSettings.AnyoneCanClose))
	}
	closeLabel := "[Close room]"
	if m.roomCloseConfirm {
		closeLabel = "[Confirm close room]"
	}
	rows = append(rows, closeLabel)
	for i := 1; i < len(rows); i++ {
		if i-1 == m.roomControlSelected {
			rows[i] = m.styles.accent.Render("> " + rows[i])
		} else {
			rows[i] = m.styles.app.Render("  " + rows[i])
		}
	}
	rows = append(rows, m.styles.status.Render(m.roomControlStatus))
	if m.roomCloseConfirm {
		rows = append(rows, m.styles.status.Render("Active members return to default."))
	}
	return rows
}
func (m model) renderRoomControl() string {
	bg := lipgloss.Color(m.cfg.Theme.Background)
	return m.chatBorderStyle().Width(m.width).Height(m.messageHeight()).Render(strings.Join(fitThemeRows(m.roomControlRows(), m.messageHeight(), m.chatInnerWidth(m.width), bg), "\n"))
}
func (m *model) activateRoomControl() {
	if m.roomControlStatus == "Updating…" || m.roomControlStatus == "Closing…" {
		return
	}
	if !m.canManageRoom() {
		m.closeRoomControl()
		return
	}
	settings := m.roomSettings
	if m.roomOwner {
		switch m.roomControlSelected {
		case 0:
			togglePersistence(&settings)
		case 1:
			cycleAutoClose(&settings)
		case 2:
			settings.AnyoneCanClose = !settings.AnyoneCanClose
		}
		if m.roomControlSelected < 3 {
			m.roomCloseConfirm = false
			if settings != m.roomSettings {
				m.roomControlStatus = "Updating…"
				if err := m.client.send(Packet{Type: "room_settings", RoomID: m.client.initialPacket.RoomID, RoomSettings: &settings}); err != nil {
					m.roomControlStatus = err.Error()
				}
			}
			return
		}
	}
	if !m.roomCloseConfirm {
		m.roomCloseConfirm = true
		return
	}
	m.roomCloseConfirm = false
	m.roomControlStatus = "Closing…"
	if err := m.client.send(Packet{Type: "room_close", RoomID: m.client.initialPacket.RoomID}); err != nil {
		m.roomControlStatus = err.Error()
	}
}
func (m *model) roomControlKey(key tea.KeyPressMsg) {
	last := 0
	if m.roomOwner {
		last = 3
	}
	switch key.Keystroke() {
	case "esc", "escape", "ctrl+o", "left":
		m.closeRoomControl()
	case "up":
		m.roomControlSelected = max(0, m.roomControlSelected-1)
		m.roomCloseConfirm = false
	case "down":
		m.roomControlSelected = min(last, m.roomControlSelected+1)
		m.roomCloseConfirm = false
	case "enter", " ":
		m.activateRoomControl()
	}
}
func (m *model) roomControlClick(x, y int) {
	if y == 0 {
		m.closeRoomControl()
		m.usersOpen = false
		return
	}
	row := y - 2
	if row == 0 {
		m.closeRoomControl()
		return
	}
	last := 1
	if m.roomOwner {
		last = 4
	}
	if row >= 1 && row <= last && row < m.messageHeight() {
		if m.roomControlSelected != row-1 {
			m.roomCloseConfirm = false
		}
		m.roomControlSelected = row - 1
		m.activateRoomControl()
	}
}

// Reuse the online roster heading, not the global Online button.
func (m model) roomControlButtonContains(x, y int) bool {
	if !m.usersOpen || !m.canManageRoom() || y != 2 {
		return false
	}
	width := m.chatInnerWidth(m.width) - m.scrollbarColumns()
	local := x - m.themeBrowserContentStartX()
	return width >= lipgloss.Width("[Settings]") && local >= width-lipgloss.Width("[Settings]") && local < width
}
