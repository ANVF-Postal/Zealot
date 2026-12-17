package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const roomRefreshInterval = 3 * time.Second

type roomRefreshMsg struct{ generation int }

type roomBrowserState struct {
	roomEntries                           []RoomInfo
	roomSort                              roomSortField
	roomSelected                          int
	roomScroll                            int
	roomDetails                           *RoomInfo
	roomDetailsScroll                     int
	roomShowMore                          bool
	roomCompactInfo                       bool
	roomLeftWidth                         int
	roomDividerDrag                       bool
	roomRailDrag                          int // 1=list, 2=info
	roomRailOffset                        int
	roomPreviousSplash, roomPreviousUsers bool
	roomRefreshGeneration                 int
	roomRefreshPending                    bool
	roomLastClick                         string
	roomLastClickAt                       time.Time
	roomCreating                          bool
	roomCreateHistory                     bool
	roomCreateFocus                       int
	roomCreateScroll                      int
	roomCreateSettings                    RoomSettings
	roomDraftBackup                       string
	roomReplyBackup                       string
}

func (m model) splashRoomButtonContains(x, y int) bool {
	start := m.themeBrowserContentStartX() + max(0, (m.chatContentWidth(m.width)-lipgloss.Width("[ROOM]"))/2)
	return m.splashOpen && !m.roomsOpen && !m.themesOpen && !m.optionsOpen && !m.commandsOpen &&
		y == 2+len(m.splashRows())-4-m.splashScroll && y >= 2 && y < 2+m.messageHeight() &&
		x >= start && x < start+lipgloss.Width("[ROOM]")
}

func (m *model) openRoomBrowser() {
	if m.roomsOpen || m.optionsOpen || m.themesOpen || m.commandsOpen || m.longReader != nil {
		return
	}
	m.roomPreviousSplash, m.roomPreviousUsers = m.splashOpen, m.usersOpen
	m.roomsOpen, m.splashOpen, m.usersOpen = true, true, false
	m.roomEntries, m.roomDetails = nil, nil
	m.roomSelected, m.roomScroll, m.roomDetailsScroll = -1, 0, 0
	m.roomCompactInfo, m.roomShowMore = false, false
	m.roomRefreshPending = false
	m.roomRefreshGeneration++
	m.roomJoinError = ""
	m.requestRooms()
}

func (m *model) closeRoomBrowser() {
	if m.roomJoinPending {
		return
	}
	if m.roomCreating {
		m.cancelRoomCreation()
	}
	m.roomsOpen = false
	m.splashOpen, m.usersOpen = m.roomPreviousSplash, m.roomPreviousUsers
	m.roomRefreshGeneration++
	m.roomRefreshPending, m.roomDividerDrag = false, false
	m.roomRailDrag = 0
}

func (m *model) requestRooms() {
	if !m.connected || m.client == nil || !m.client.initialPacket.RoomBrowser {
		m.roomJoinError = "Room browsing requires an updated Zealot daemon."
		return
	}
	if err := m.client.send(Packet{Type: "list_rooms"}); err != nil {
		m.roomJoinError = err.Error()
	}
}

func (m *model) scheduleRoomRefresh() tea.Cmd {
	if !m.roomsOpen || m.roomRefreshPending {
		return nil
	}
	m.roomRefreshPending = true
	gen := m.roomRefreshGeneration
	return tea.Tick(roomRefreshInterval, func(time.Time) tea.Msg { return roomRefreshMsg{gen} })
}

func (m model) selectedRoom() (RoomInfo, bool) {
	if m.roomSelected < 0 || m.roomSelected >= len(m.roomEntries) {
		return RoomInfo{}, false
	}
	return m.roomEntries[m.roomSelected], true
}

func (m *model) requestRoomInfo() {
	if info, ok := m.selectedRoom(); ok && m.connected && m.client != nil {
		if err := m.client.send(Packet{Type: "room_info", Room: info.Name, RoomID: info.ID}); err != nil {
			m.roomJoinError = err.Error()
		}
	}
}

func (m *model) updateRoomDirectory(rooms []RoomInfo) {
	old, had := m.selectedRoom()
	oldIndex := m.roomSelected
	wasVisible := oldIndex >= m.roomScroll && oldIndex < m.roomScroll+m.roomVisibleRows()
	m.roomEntries = append([]RoomInfo(nil), rooms...)
	m.sortRoomEntries()
	selected := -1
	for i, room := range m.roomEntries {
		if had && room.Name == old.Name && room.ID == old.ID {
			selected = i
			break
		}
		if !had && room.Name == m.room {
			selected = i
			break
		}
	}
	if selected < 0 && len(m.roomEntries) > 0 {
		selected = min(max(0, m.roomSelected), len(m.roomEntries)-1)
	}
	m.roomSelected = selected
	if oldIndex != selected {
		m.roomLastClick = ""
	}
	current, ok := m.selectedRoom()
	if !had || !ok || current.ID != old.ID || current.Name != old.Name {
		m.roomDetails = nil
		m.roomDetailsScroll = 0
		m.roomShowMore = false
	}
	m.clampRoomBrowser()
	if !had || !ok || current.ID != old.ID || current.Name != old.Name || wasVisible && oldIndex != selected {
		m.revealRoomSelection()
	}
	m.requestRoomInfo()
}

func (m *model) selectRoom(index int) {
	if index < 0 || index >= len(m.roomEntries) || index == m.roomSelected {
		return
	}
	m.roomSelected = index
	m.roomDetails = nil
	m.roomDetailsScroll = 0
	m.roomShowMore = false
	m.roomJoinError = ""
	m.revealRoomSelection()
	m.clampRoomBrowser()
	m.requestRoomInfo()
}

func (m model) roomCompact() bool {
	return m.compactMode(m.width) || m.chatInnerWidth(m.width) < 28
}

func (m model) roomWidths() (left, right int) {
	total := m.chatInnerWidth(m.width)
	if m.roomCompact() {
		return total, 0
	}
	total--
	lo, hi := themeBrowserLeftBounds(total)
	left = m.roomLeftWidth
	if left == 0 {
		left = total * 3 / 5
	}
	left = min(max(lo, left), hi)
	return left, total - left
}

func (m model) roomVisibleRows() int     { return max(0, m.messageHeight()-3) }
func (m model) roomInfoVisibleRows() int { return max(0, m.messageHeight()-2) }

func (m *model) revealRoomSelection() {
	visible := m.roomVisibleRows()
	if m.roomSelected >= 0 && visible > 0 {
		if m.roomSelected < m.roomScroll {
			m.roomScroll = m.roomSelected
		}
		if m.roomSelected >= m.roomScroll+visible {
			m.roomScroll = m.roomSelected - visible + 1
		}
	}
}

func (m *model) clampRoomBrowser() {
	visible := m.roomVisibleRows()
	m.roomScroll = min(max(0, m.roomScroll), max(0, len(m.roomEntries)-visible))
	m.roomDetailsScroll = min(max(0, m.roomDetailsScroll), max(0, len(m.roomInfoRows())-m.roomInfoVisibleRows()))
	if !m.roomCompact() {
		m.roomCompactInfo = false
	}
}

func roomDisplayName(room RoomInfo) string {
	if room.Name == "lobby" {
		return "default"
	}
	return strings.ReplaceAll(room.Name, "_", " ")
}

func (m model) roomInfoRows() []string {
	info, ok := m.selectedRoom()
	if !ok {
		return []string{m.styles.system.Render("No room selected.")}
	}
	if m.roomDetails != nil && m.roomDetails.ID == info.ID && m.roomDetails.Name == info.Name {
		info = *m.roomDetails
	}
	rows := []string{m.styles.accent.Render(roomDisplayName(info)),
		m.styles.app.Render(fmt.Sprintf("Online users: %d", roomActiveCount(info))),
		m.styles.app.Render(fmt.Sprintf("Total users: %d", info.Online)),
		m.styles.app.Render("History: " + map[bool]string{true: "Enabled", false: "Disabled"}[info.HistoryEnabled]),
		m.styles.app.Render("Persistent: " + yesNo(info.Settings.Persistent)),
	}
	if info.Settings.Persistent {
		if info.Settings.AutoCloseSeconds > 0 {
			if info.IdleDeadline != nil {
				rows = append(rows, m.styles.app.Render("Closes in: "+roomDurationLabel(max(0, int(time.Until(*info.IdleDeadline).Seconds())))))
			} else {
				rows = append(rows, m.styles.app.Render("Auto-close: "+roomDurationLabel(info.Settings.AutoCloseSeconds)+" when empty"))
			}
		} else {
			rows = append(rows, m.styles.app.Render("Auto-close: Never"))
		}
	}
	if info.Name == m.room {
		rows = append(rows, m.styles.system.Render("Currently connected"))
	} else if m.roomMemberships[info.Name] != nil {
		rows = append(rows, m.styles.system.Render("Joined (away)"), m.styles.accent.Render("[Leave room]"))
	}
	rows = append(rows, "", m.styles.accent.Render("Connected users:"))
	if m.roomDetails == nil {
		return append(rows, m.styles.system.Render("Loading…"))
	}
	users := m.roomDetails.Users
	limit := len(users)
	if !m.roomShowMore {
		limit = min(20, limit)
	}
	for _, user := range users[:limit] {
		style := m.styles.app.Foreground(lipgloss.Color(m.displayUsernameColor(user.Color)))
		if user.Away {
			style = m.styles.status
		}
		rows = append(rows, style.Render("  "+m.rosterDisplayName(user)))
	}
	if len(users) == 0 {
		rows = append(rows, m.styles.system.Render("  Nobody is here yet."))
	}
	if len(users) > 20 {
		label := fmt.Sprintf("[Show more — %d remaining]", len(users)-20)
		if m.roomShowMore {
			label = "[Show less]"
		}
		rows = append(rows, m.styles.accent.Render(label))
	}
	return rows
}

// The wire's Online count includes parked connections for compatibility.
// In the browser, Online means foreground users; Total includes away users.
func roomActiveCount(info RoomInfo) int { return max(0, info.Online-info.Away) }

type roomSortField int

const (
	roomSortName roomSortField = iota
	roomSortOnline
	roomSortTotal
	roomSortHistory
)

func (m *model) sortRoomEntries() {
	sort.SliceStable(m.roomEntries, func(i, j int) bool {
		a, b := m.roomEntries[i], m.roomEntries[j]
		switch m.roomSort {
		case roomSortOnline:
			if x, y := roomActiveCount(a), roomActiveCount(b); x != y {
				return x > y
			}
		case roomSortTotal:
			if a.Online != b.Online {
				return a.Online > b.Online
			}
		case roomSortHistory:
			if a.HistoryEnabled != b.HistoryEnabled {
				return a.HistoryEnabled
			}
		}
		x, y := strings.ToLower(roomDisplayName(a)), strings.ToLower(roomDisplayName(b))
		if x != y {
			return x < y
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
}
func (m *model) setRoomSort(field roomSortField) {
	selected, had := m.selectedRoom()
	m.roomSort = field
	m.roomLastClick = ""
	m.sortRoomEntries()
	if had {
		for i, info := range m.roomEntries {
			if info.Name == selected.Name && info.ID == selected.ID {
				m.roomSelected = i
				break
			}
		}
	}
	m.revealRoomSelection()
	m.clampRoomBrowser()
}

// Header and body share the exact same measured column starts and widths.
// Wide panes get full labels; narrow panes keep all four columns readable
// using abbreviations before finally falling back to names alone.
type roomColumnLayout struct {
	widths [4]int
	labels [4]string
	arrow  int
	gap    int
}

func (m model) roomColumns(width int) roomColumnLayout {
	c := roomColumnLayout{labels: [4]string{"Name", "Online", "Total", "History"}, gap: 1}
	if width <= 0 {
		return c
	}
	if m.roomCompact() && width >= 9 {
		c.arrow = 1
	}
	available := width - c.arrow
	if available < 25 {
		c.labels = [4]string{"Name", "On", "Tot", "Hist"}
	}
	if available < 16 {
		c.labels = [4]string{"N", "O", "T", "H"}
	}
	if available < 7 {
		c.widths[0] = available
		c.labels[0] = "Name"
		return c
	}
	remaining := available - 3*c.gap
	for i := 1; i < 4; i++ {
		c.widths[i] = lipgloss.Width(c.labels[i])
		remaining -= c.widths[i]
	}
	c.widths[0] = max(1, remaining)
	return c
}
func (c roomColumnLayout) start(i int) int {
	if i == 0 {
		return 0
	}
	x := c.widths[0] + c.arrow
	for j := 1; j <= i; j++ {
		if c.widths[j] > 0 {
			x += c.gap
		}
		if j < i {
			x += c.widths[j]
		}
	}
	return x
}
func (m model) roomHeaderAt(x, y int) (roomSortField, bool) {
	if !m.roomsOpen || m.roomCreating || m.roomCompact() && m.roomCompactInfo || y != 3 || m.messageHeight() < 2 {
		return 0, false
	}
	left, _ := m.roomWidths()
	width := max(0, left-m.scrollbarColumns())
	x -= m.themeBrowserContentStartX()
	c := m.roomColumns(width)
	for i, label := range c.labels {
		start := c.start(i)
		labelWidth := min(c.widths[i], lipgloss.Width(label))
		if labelWidth > 0 && x >= start && x < start+labelWidth {
			return roomSortField(i), true
		}
	}
	return 0, false
}
func (m model) renderRoomDirectoryHeader(width int) string {
	c := m.roomColumns(width)
	bg := lipgloss.Color(m.cfg.Theme.Background)
	hover, hovered := m.roomHeaderAt(m.lastMouseX, m.lastMouseY)
	hovered = hovered && m.mousePositionKnown && !m.cfg.DisableMouse
	row := ""
	for i, label := range c.labels {
		if c.widths[i] == 0 {
			continue
		}
		if i > 0 {
			row += m.styles.app.Render(strings.Repeat(" ", c.gap))
		}
		style := m.styles.status
		if roomSortField(i) == m.roomSort {
			style = m.styles.accent
		}
		if hovered && hover == roomSortField(i) {
			style = style.Background(lipgloss.Color(m.cfg.Theme.MentionBackgroundColor))
		}
		row += fitThemeRowWithBackground(style.Render(truncateANSI(label, c.widths[i])), c.widths[i], bg)
		if i == 0 && c.arrow > 0 {
			row += m.styles.app.Render(strings.Repeat(" ", c.arrow))
		}
	}
	return fitThemeRowWithBackground(row, width, bg)
}

func (m model) renderRoomDirectoryRow(info RoomInfo, index, width int) string {
	c := m.roomColumns(width)
	bg := lipgloss.Color(m.cfg.Theme.Background)
	nameStyle := m.styles.app
	if index == m.roomSelected {
		nameStyle = m.styles.accent
	}
	name := roomDisplayName(info)
	if info.Name == m.room {
		name += " *"
	}
	historyStyle := m.styles.status
	value := "Off"
	if info.HistoryEnabled {
		historyStyle = m.styles.accent
		value = "On"
	}
	values := [4]string{name, fmt.Sprint(roomActiveCount(info)), fmt.Sprint(info.Online), value}
	styles := [4]lipgloss.Style{nameStyle, m.styles.app, m.styles.app, historyStyle}
	row := ""
	for i, v := range values {
		if c.widths[i] == 0 {
			continue
		}
		if i > 0 {
			row += m.styles.app.Render(strings.Repeat(" ", c.gap))
		}
		row += fitThemeRowWithBackground(styles[i].Render(truncateANSI(v, c.widths[i])), c.widths[i], bg)
		if i == 0 && c.arrow > 0 {
			row += m.styles.accent.Render(">")
		}
	}
	return fitThemeRowWithBackground(row, width, bg)
}

func (m model) roomHead(left, right string, width int) string {
	bg := lipgloss.Color(m.cfg.Theme.Background)
	if lipgloss.Width(right) > width {
		return fitThemeRowWithBackground(left, width, bg)
	}
	gap := max(0, width-lipgloss.Width(right))
	return fitThemeRowWithBackground(left, gap, bg) + right
}

func (m model) roomRail(total, visible, scroll, index int) string {
	if m.cfg.HideScrollbars {
		return ""
	}
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.BorderColor)).Background(lipgloss.Color(m.cfg.Theme.Background))
	top, thumb, track := scrollbarGeometry(total, visible, visible, scroll)
	glyph := "│"
	if total > visible && index < track && index >= top && index < top+thumb {
		glyph = "█"
	}
	return m.renderScrollbarGlyph(style, glyph)
}

func (m model) renderRoomList(width, height int) []string {
	bg := lipgloss.Color(m.cfg.Theme.Background)
	bodyWidth := max(0, width-m.scrollbarColumns())
	rows := []string{m.roomHead(m.styles.accent.Render("ROOMS"), m.styles.accent.Render("[Create]"), width)}
	rows = append(rows, m.renderRoomDirectoryHeader(bodyWidth))
	for i := 0; i < m.roomVisibleRows(); i++ {
		index := m.roomScroll + i
		line := ""
		if index < len(m.roomEntries) {
			line = m.renderRoomDirectoryRow(m.roomEntries[index], index, bodyWidth)
		}
		rows = append(rows, fitThemeRowWithBackground(line, bodyWidth, bg)+m.roomRail(len(m.roomEntries), m.roomVisibleRows(), m.roomScroll, i))
	}
	actions := "[Refresh]"
	if m.roomCompact() {
		actions = "[Join] [Refresh]"
	}
	status := m.roomJoinError
	if m.roomJoinPending {
		status = "Joining…"
	}
	rows = append(rows, m.roomHead(m.styles.status.Render(status), m.styles.accent.Render(actions), width))
	return fitThemeRows(rows, height, width, bg)
}

func (m model) renderRoomInfo(width, height int) []string {
	bg := lipgloss.Color(m.cfg.Theme.Background)
	head := "ROOM INFO"
	if m.roomCompact() {
		head = "[Back]"
	}
	rows := []string{m.roomHead(m.styles.accent.Render(head), m.styles.accent.Render("[Join]"), width)}
	lines := m.roomInfoRows()
	scroll := min(m.roomDetailsScroll, max(0, len(lines)-m.roomInfoVisibleRows()))
	bodyWidth := max(0, width-m.scrollbarColumns())
	for i := 0; i < m.roomInfoVisibleRows(); i++ {
		line := ""
		if i+scroll < len(lines) {
			line = lines[i+scroll]
		}
		rows = append(rows, fitThemeRowWithBackground(line, bodyWidth, bg)+m.roomRail(len(lines), m.roomInfoVisibleRows(), scroll, i))
	}
	status := m.roomJoinError
	if m.roomJoinPending {
		status = "Joining…"
	}
	rows = append(rows, m.styles.status.Render(status))
	return fitThemeRows(rows, height, width, bg)
}

func (m model) renderRoomBrowser() string {
	left, right := m.roomWidths()
	height := max(1, m.messageHeight())
	bg := lipgloss.Color(m.cfg.Theme.Background)
	var content string
	if m.roomCreating {
		rows := m.roomCreationRows()
		offset := m.roomCreationOffset()
		content = strings.Join(fitThemeRows(rows[offset:], height, m.chatInnerWidth(m.width), bg), "\n")
	} else if right == 0 {
		rows := m.renderRoomList(left, height)
		if m.roomCompactInfo {
			rows = m.renderRoomInfo(left, height)
		}
		content = strings.Join(rows, "\n")
	} else {
		divider := lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.BorderColor)).Background(bg).Render("│")
		rail := make([]string, height)
		for i := range rail {
			rail[i] = divider
		}
		content = lipgloss.JoinHorizontal(lipgloss.Top, strings.Join(m.renderRoomList(left, height), "\n"), strings.Join(rail, "\n"), strings.Join(m.renderRoomInfo(right, height), "\n"))
	}
	return m.chatBorderStyle().Width(m.width).Height(m.messageHeight()).Render(content)
}

func (m *model) joinSelectedRoom() tea.Cmd {
	if info, ok := m.selectedRoom(); ok {
		return m.beginRoomJoin(info, "join", false)
	}
	return nil
}
func (m *model) beginRoomCreation() {
	if m.roomJoinPending {
		return
	}
	m.roomCreating = true
	m.roomCreateHistory = false
	m.roomCreateFocus = -1
	m.roomCreateScroll = 0
	m.roomCreateSettings = RoomSettings{}
	m.roomDraftBackup = m.input.Value()
	m.roomReplyBackup = m.replyTargetID
	m.replyTargetID = ""
	m.input.Placeholder = "Enter room name…"
	m.input.Focus()
	if m.isTyping && m.client != nil {
		m.sendTyping(false)
	}
	m.isTyping = false
	m.typingWhisperTarget = ""
	m.typingTimerPending = false
	m.typingGeneration++
	m.input.Reset()
	m.input.CharLimit = 64
	m.roomJoinError = ""
	m.resizeInput()
}
func (m *model) cancelRoomCreation() {
	m.roomCreating = false
	m.replyTargetID = m.roomReplyBackup
	m.roomReplyBackup = ""
	m.input.Placeholder = "Type a message…"
	m.input.Focus()
	m.input.Reset()
	m.input.CharLimit = maxLongMessage
	m.input.SetValue(m.roomDraftBackup)
	if !m.longComposerDraft() {
		m.input.CharLimit = maxMessage
	}
	m.roomDraftBackup = ""
	m.resizeInput()
}
func (m *model) finishRoomCreation() tea.Cmd {
	name := strings.TrimSpace(m.input.Value())
	if !validRoomName(name) || cleanRoom(name) == "lobby" {
		m.roomJoinError = "Use 1–64 letters, digits, spaces, hyphens or underscores."
		return nil
	}
	history := m.roomCreateHistory
	settings := m.roomCreateSettings
	m.cancelRoomCreation()
	return m.beginRoomJoin(RoomInfo{Name: cleanRoom(name), Settings: settings}, "create", history)
}
func (m *model) roomBrowserKey(key tea.KeyPressMsg) tea.Cmd {
	if m.roomCreating {
		return m.roomCreationKey(key)
	}
	if m.roomCompact() && m.roomCompactInfo {
		switch key.Keystroke() {
		case "up":
			m.roomScrollBy(true, -1)
			return nil
		case "down":
			m.roomScrollBy(true, 1)
			return nil
		case "pgup":
			m.roomScrollBy(true, -m.roomInfoVisibleRows())
			return nil
		case "pgdown":
			m.roomScrollBy(true, m.roomInfoVisibleRows())
			return nil
		}
	}
	switch key.Keystroke() {
	case "esc", "escape", "ctrl+r":
		if m.roomCompact() && m.roomCompactInfo {
			m.roomCompactInfo = false
		} else {
			m.closeRoomBrowser()
		}
	case "up":
		m.selectRoom(m.roomSelected - 1)
	case "down":
		m.selectRoom(m.roomSelected + 1)
	case "pgup":
		m.selectRoom(max(0, m.roomSelected-max(1, m.roomVisibleRows())))
	case "pgdown":
		m.selectRoom(min(len(m.roomEntries)-1, m.roomSelected+max(1, m.roomVisibleRows())))
	case "right":
		if m.roomCompact() {
			m.roomCompactInfo = true
		}
	case "left":
		m.roomCompactInfo = false
	case "enter":
		return m.joinSelectedRoom()
	case "n":
		m.setRoomSort(roomSortName)
	case "o":
		m.setRoomSort(roomSortOnline)
	case "t":
		m.setRoomSort(roomSortTotal)
	case "h":
		m.setRoomSort(roomSortHistory)
	case "r":
		m.requestRooms()
	case "c":
		m.beginRoomCreation()
	case "alt+up":
		m.roomScrollBy(true, -1)
	case "alt+down":
		m.roomScrollBy(true, 1)
	case "l":
		m.leaveSelectedRoom()
	case "s":
		m.roomShowMore = !m.roomShowMore
		m.clampRoomBrowser()
	}
	return nil
}

func (m *model) setRoomDivider(x int) {
	left, _ := m.roomWidths()
	if m.roomCompact() {
		return
	}
	total := m.chatInnerWidth(m.width) - 1
	lo, hi := themeBrowserLeftBounds(total)
	m.roomLeftWidth = min(max(lo, x-m.themeBrowserContentStartX()), hi)
	if left != m.roomLeftWidth {
		m.clampRoomBrowser()
	}
}

func (m *model) roomScrollBy(info bool, delta int) {
	if info {
		m.roomDetailsScroll = min(max(0, m.roomDetailsScroll+delta), max(0, len(m.roomInfoRows())-m.roomInfoVisibleRows()))
	} else {
		m.roomScroll = min(max(0, m.roomScroll+delta), max(0, len(m.roomEntries)-m.roomVisibleRows()))
	}
}

func (m *model) roomDragRail(y int) {
	total, visible, scroll, start := len(m.roomEntries), m.roomVisibleRows(), m.roomScroll, 4
	if m.roomRailDrag == 2 {
		total, visible, scroll, start = len(m.roomInfoRows()), m.roomInfoVisibleRows(), m.roomDetailsScroll, 3
	}
	_, thumb, track := scrollbarGeometry(total, visible, visible, scroll)
	offset := scrollbarScrollForThumb(y-start-m.roomRailOffset, total, visible, track, thumb)
	if m.roomRailDrag == 2 {
		m.roomDetailsScroll = offset
	} else {
		m.roomScroll = offset
	}
}

func (m *model) roomBrowserClick(x, y int) tea.Cmd {
	if y == 0 {
		m.closeRoomBrowser()
		return nil
	}
	x -= m.themeBrowserContentStartX()
	row := y - 2
	height := m.messageHeight()
	if row < 0 || row >= height || x < 0 || x >= m.chatInnerWidth(m.width) {
		return nil
	}
	if m.roomCreating {
		return m.roomCreationClick(x, row)
	}
	if field, ok := m.roomHeaderAt(x+m.themeBrowserContentStartX(), y); ok {
		m.setRoomSort(field)
		return nil
	}
	left, right := m.roomWidths()
	if right > 0 && x == left {
		m.roomDividerDrag = true
		return nil
	}
	info := m.roomCompact() && m.roomCompactInfo || right > 0 && x > left
	width := left
	if info && right > 0 {
		x -= left + 1
		width = right
	}
	if info {
		if row == 0 {
			if x >= width-lipgloss.Width("[Join]") {
				return m.joinSelectedRoom()
			}
			if m.roomCompact() {
				m.roomCompactInfo = false
			}
			return nil
		}
		if row >= 1 && row < height-1 {
			if !m.cfg.HideScrollbars && x == width-1 {
				m.roomRailDrag = 2
				m.roomRailOffset = 0
				m.roomDragRail(y)
				return nil
			}
			lines := m.roomInfoRows()
			index := m.roomDetailsScroll + row - 1
			if index < len(lines) && strings.HasPrefix(stripANSISequences(lines[index]), "[Leave room]") {
				m.leaveSelectedRoom()
			}
			if index < len(lines) && strings.HasPrefix(stripANSISequences(lines[index]), "[Show ") {
				m.roomShowMore = !m.roomShowMore
				m.clampRoomBrowser()
			}
		}
		return nil
	}
	if row == 0 && x >= width-lipgloss.Width("[Create]") {
		m.beginRoomCreation()
		return nil
	}
	if row == height-1 {
		if x >= width-lipgloss.Width("[Refresh]") {
			m.requestRooms()
		}
		if m.roomCompact() && x >= width-lipgloss.Width("[Join] [Refresh]") && x < width-lipgloss.Width("[Refresh]") {
			return m.joinSelectedRoom()
		}
		return nil
	}
	if row >= 2 && row < height-1 {
		if !m.cfg.HideScrollbars && x == width-1 {
			m.roomRailDrag = 1
			m.roomRailOffset = 0
			m.roomDragRail(y)
			return nil
		}
		index := m.roomScroll + row - 2
		if index >= len(m.roomEntries) {
			return nil
		}
		room := m.roomEntries[index]
		columns := m.roomColumns(width - m.scrollbarColumns())
		name := columns.widths[0]
		if columns.arrow > 0 && x == name {
			m.selectRoom(index)
			m.roomCompactInfo = true
			return nil
		}
		key := room.Name + "\x00" + room.ID
		double := x < name && m.roomLastClick == key && time.Since(m.roomLastClickAt) < 400*time.Millisecond
		m.selectRoom(index)
		m.roomLastClick = ""
		if x < name {
			m.roomLastClick = key
			m.roomLastClickAt = time.Now()
		}
		if double {
			m.roomLastClick = ""
			return m.joinSelectedRoom()
		}
	}
	return nil
}

// Leaving is deliberate and releases only a parked membership, unlike a room
// switch. Its locally retained transcript and draft are discarded.
func (m *model) leaveSelectedRoom() {
	info, ok := m.selectedRoom()
	if !ok || info.Name == m.room || m.roomJoinPending {
		return
	}
	joined := m.roomMemberships[info.Name]
	if joined == nil || joined.client.initialPacket.RoomID != info.ID {
		return
	}
	m.roomConnections.remove(joined.client)
	delete(m.roomMemberships, info.Name)
	m.roomDetails = nil
	m.requestRooms()
}
