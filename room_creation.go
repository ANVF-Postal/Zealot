package main

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const roomCreateFirstRow = 3

func (m model) roomCreationOptionCount() int {
	if m.client != nil && m.client.initialPacket.RoomLifecycle {
		return 4
	}
	return 1
}
func (m model) roomCreationActionRow() int {
	return roomCreateFirstRow + m.roomCreationOptionCount() + 1
}
func (m model) roomCreationValues() []string {
	values := []string{onOff(m.roomCreateHistory)}
	if m.roomCreationOptionCount() > 1 {
		values = append(values, onOff(m.roomCreateSettings.Persistent), autoCloseLabel(m.roomCreateSettings), onOff(m.roomCreateSettings.AnyoneCanClose))
	}
	return values
}
func (m model) roomCreationButton(label string, focus int) string {
	style := m.styles.accent
	if m.roomCreateFocus == focus {
		style = style.Background(lipgloss.Color(m.cfg.Theme.MentionBackgroundColor))
	}
	return style.Render(label)
}

// All option values start in the same column, regardless of label length.
// Under extreme width pressure, shorten labels rather than wrapping buttons.
func (m model) roomCreationRows() []string {
	width := m.chatInnerWidth(m.width)
	bg := lipgloss.Color(m.cfg.Theme.Background)
	labels := []string{"History:", "Persistent:", "Auto-close:", "Anyone can close:"}
	if width < 30 {
		labels[3] = "Anyone close:"
	}
	labelWidth := 0
	for _, label := range labels[:m.roomCreationOptionCount()] {
		labelWidth = max(labelWidth, lipgloss.Width(label)+1)
	}
	labelWidth = min(labelWidth, max(1, width-11))
	rows := []string{m.styles.accent.Render("CREATE ROOM"), m.styles.app.Render("Enter room name in the message box."), ""}
	for i, value := range m.roomCreationValues() {
		label := fitThemeRowWithBackground(m.styles.app.Render(truncateANSI(labels[i], max(1, labelWidth-1))), labelWidth, bg)
		button := m.roomCreationButton(value, i)
		if i == 2 && !m.roomCreateSettings.Persistent && m.roomCreateFocus != i {
			button = m.styles.status.Render(value)
		}
		rows = append(rows, label+button)
	}
	n := m.roomCreationOptionCount()
	rows = append(rows, "", m.roomCreationButton("[Cancel]", n)+m.styles.app.Render("  ")+m.roomCreationButton("[Create & Join]", n+1), m.styles.status.Render(m.roomJoinError))
	return rows
}
func (m model) roomCreationOffset() int {
	return min(max(0, m.roomCreateScroll), max(0, len(m.roomCreationRows())-max(1, m.messageHeight())))
}
func (m *model) revealRoomCreationFocus() {
	height := max(1, m.messageHeight())
	row := 0
	if m.roomCreateFocus >= 0 {
		row = roomCreateFirstRow + m.roomCreateFocus
		if m.roomCreateFocus >= m.roomCreationOptionCount() {
			row = m.roomCreationActionRow()
		}
	}
	if row < m.roomCreateScroll {
		m.roomCreateScroll = row
	}
	if row >= m.roomCreateScroll+height {
		m.roomCreateScroll = row - height + 1
	}
	m.roomCreateScroll = m.roomCreationOffset()
}
func (m *model) selectRoomCreationFocus(focus int) {
	m.roomCreateFocus = focus
	if focus == -1 {
		m.input.Focus()
	} else {
		m.input.Blur()
	}
	m.revealRoomCreationFocus()
}
func (m *model) scrollRoomCreation(delta int) {
	m.roomCreateScroll = min(max(0, m.roomCreateScroll+delta), max(0, len(m.roomCreationRows())-max(1, m.messageHeight())))
}
func (m *model) activateRoomCreationFocus() tea.Cmd {
	switch m.roomCreateFocus {
	case -1:
		return m.finishRoomCreation()
	case 0:
		m.roomCreateHistory = !m.roomCreateHistory
	default:
		switch {
		case m.roomCreateFocus == m.roomCreationOptionCount():
			m.cancelRoomCreation()
		case m.roomCreateFocus == m.roomCreationOptionCount()+1:
			return m.finishRoomCreation()
		case m.roomCreateFocus == 1:
			togglePersistence(&m.roomCreateSettings)
		case m.roomCreateFocus == 2:
			cycleAutoClose(&m.roomCreateSettings)
		case m.roomCreateFocus == 3:
			m.roomCreateSettings.AnyoneCanClose = !m.roomCreateSettings.AnyoneCanClose
		}
	}
	return nil
}
func (m *model) roomCreationKey(key tea.KeyPressMsg) tea.Cmd {
	n := m.roomCreationOptionCount()
	focus := m.roomCreateFocus
	switch key.Keystroke() {
	case "esc", "escape":
		m.cancelRoomCreation()
	case "tab":
		focus++
		if focus > n+1 {
			focus = -1
		}
		m.selectRoomCreationFocus(focus)
	case "shift+tab":
		focus--
		if focus < -1 {
			focus = n + 1
		}
		m.selectRoomCreationFocus(focus)
	case "up":
		// From the composer (below the form), Up reaches Create & Join.
		if focus == -1 {
			focus = n + 1
		} else if focus >= n {
			focus = n - 1
		} else {
			focus--
		}
		m.selectRoomCreationFocus(focus)
	case "down":
		if focus >= n {
			focus = -1
		} else {
			focus++
		}
		m.selectRoomCreationFocus(focus)
	case "left", "right":
		if focus >= n {
			if key.Keystroke() == "left" {
				m.selectRoomCreationFocus(n)
			} else {
				m.selectRoomCreationFocus(n + 1)
			}
		}
		if focus >= 0 && focus < n {
			if focus == 2 && key.Keystroke() == "left" {
				previousAutoClose(&m.roomCreateSettings)
				return nil
			}
			return m.activateRoomCreationFocus()
		}
		if focus == -1 {
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(key)
			return cmd
		}
	case "enter":
		return m.activateRoomCreationFocus()
	case "space", " ":
		if focus >= 0 {
			return m.activateRoomCreationFocus()
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(key)
		return cmd
	case "pgup":
		m.scrollRoomCreation(-max(1, m.messageHeight()))
	case "pgdown":
		m.scrollRoomCreation(max(1, m.messageHeight()))
	default:
		// Names remain editable without a function-key mode. Typing in the
		// form returns focus to the existing composer.
		if focus >= 0 {
			if key.Text == "" {
				switch key.Keystroke() {
				case "backspace", "delete", "home", "end", "ctrl+a", "ctrl+v":
				default:
					return nil
				}
			}
			m.selectRoomCreationFocus(-1)
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(key)
		return cmd
	}
	return nil
}
func (m *model) roomCreationClick(x, row int) tea.Cmd {
	row += m.roomCreationOffset()
	n := m.roomCreationOptionCount()
	if row >= roomCreateFirstRow && row < roomCreateFirstRow+n {
		m.selectRoomCreationFocus(row - roomCreateFirstRow)
		return m.activateRoomCreationFocus()
	}
	if row == m.roomCreationActionRow() {
		if x >= 0 && x < lipgloss.Width("[Cancel]") {
			m.selectRoomCreationFocus(n)
			return m.activateRoomCreationFocus()
		}
		start := lipgloss.Width("[Cancel]  ")
		if x >= start && x < start+lipgloss.Width("[Create & Join]") {
			m.selectRoomCreationFocus(n + 1)
			return m.activateRoomCreationFocus()
		}
	}
	return nil
}

func previousAutoClose(settings *RoomSettings) {
	if !settings.Persistent {
		return
	}
	if settings.AutoCloseSeconds == 0 {
		settings.AutoCloseSeconds = maxRoomIdleSeconds
		return
	}
	for _, seconds := range []int{maxRoomIdleSeconds, 7 * 86400, defaultRoomIdleSeconds, 3600} {
		if seconds < settings.AutoCloseSeconds {
			settings.AutoCloseSeconds = seconds
			return
		}
	}
	settings.AutoCloseSeconds = 0
}
