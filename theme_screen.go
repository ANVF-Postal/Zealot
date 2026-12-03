package main

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"charm.land/lipgloss/v2"
)

// themeListEntry flattens a preset from a pack for the two-pane browser.
type themeListEntry struct {
	Preset     ThemePreset
	PackName   string
	ThemeCount int
	FileName   string
}

func flattenThemePacks(packs []ThemePack) []themeListEntry {
	var entries []themeListEntry
	builtInDescriptions := make(map[string]string)
	for _, preset := range defaultThemePack().Themes {
		builtInDescriptions[strings.ToLower(preset.ID)] = preset.Description
	}
	for _, pack := range packs {
		for _, preset := range pack.Themes {
			// Existing installations may have the original built-in pack without
			// description fields. Supply the shipped copy in memory rather than
			// rewriting a user-customized default-themes.toml file.
			if preset.Description == "" && strings.EqualFold(pack.FileName, defaultThemePackFilename) {
				preset.Description = builtInDescriptions[strings.ToLower(preset.ID)]
			}
			entries = append(entries, themeListEntry{
				Preset: preset, PackName: pack.PackName, ThemeCount: len(pack.Themes), FileName: pack.FileName,
			})
		}
	}
	return entries
}

func (m *model) openThemeBrowser() {
	packs, err := loadThemePacks()
	m.themesOpen = true
	m.splashOpen = true
	m.usersOpen = false
	m.themeError = ""
	// Opening the theme browser must not steal focus from the always-visible
	// composer; keep the textarea ready for immediate typing.
	m.input.Focus()
	m.themeEntries = nil
	m.themeSelected = 0
	m.themeScroll = 0
	m.themeDetailsScroll = 0
	m.themePacking = false
	m.themePackNaming = false
	m.themePackSelected = nil
	m.themeShareConfirm = false
	m.themeIncoming = nil
	m.themeIncomingSender = ""
	if err != nil {
		m.themeError = err.Error()
		return
	}
	m.themeEntries = flattenThemePacks(packs)
	for i, entry := range m.themeEntries {
		if entry.Preset.Colors == m.cfg.Theme {
			m.themeSelected = i
			break
		}
	}
	m.themeDirty = false
	m.themeEditField = ""
	m.themeEditError = ""
	if len(m.themeEntries) > 0 {
		m.themeSavedPreset = m.themeEntries[m.themeSelected].Preset
	}
	m.clampThemeSelection()
}

func (m *model) themeVisibleRows() int {
	// The title and separator occupy two rows inside the chat viewport.
	// The viewport height itself already excludes the outer frame.
	return max(1, m.messageHeight()-2)
}

func (m *model) clampThemeSelection() {
	if len(m.themeEntries) == 0 {
		m.themeSelected = 0
		m.themeScroll = 0
		return
	}
	m.themeSelected = min(max(0, m.themeSelected), len(m.themeEntries)-1)
	visible := m.themeVisibleRows()
	maxScroll := max(0, len(m.themeEntries)-visible)
	if m.themeSelected < m.themeScroll {
		m.themeScroll = m.themeSelected
	}
	if m.themeSelected >= m.themeScroll+visible {
		m.themeScroll = m.themeSelected-visible+1
	}
	m.themeScroll = min(max(0, m.themeScroll), maxScroll)
}

func (m *model) moveThemeSelection(delta int) {
	if len(m.themeEntries) == 0 {
		return
	}
	if m.themeDirty || m.themeEditField != "" {
		m.themeEditError = "Save the current edits before selecting another theme."
		return
	}
	m.themeSelected += delta
	m.clampThemeSelection()
	m.themeDetailsScroll = 0
	if len(m.themeEntries) > 0 {
		m.themeSavedPreset = m.themeEntries[m.themeSelected].Preset
	}
}

func themeBrowserLeftWidth(total int) int {
	if total < 27 {
		return max(1, total/2)
	}
	return min(30, max(14, total/3))
}

// themeBrowserLeftBounds keeps both columns usable while allowing the divider
// to move. The available width excludes the one-cell divider.
func themeBrowserLeftBounds(total int) (int, int) {
	if total <= 2 {
		return 1, 1
	}
	minLeft := min(12, max(1, total/3))
	minRight := min(16, max(1, total/3))
	if minLeft+minRight > total {
		minLeft = max(1, total/2)
		minRight = max(1, total-minLeft)
	}
	maxLeft := max(minLeft, total-minRight)
	return minLeft, maxLeft
}

func (m model) themeBrowserColumnWidths() (int, int) {
	columns := max(1, m.chatInnerWidth(m.width)-1) // reserve the divider cell
	left := m.themeLeftWidth
	if left <= 0 {
		left = themeBrowserLeftWidth(columns)
	}
	minLeft, maxLeft := themeBrowserLeftBounds(columns)
	left = min(max(left, minLeft), maxLeft)
	return left, max(1, columns-left)
}

func (m model) themeBrowserContentStartX() int {
	if m.sideBordersHidden(m.width) {
		return 0
	}
	return 1
}

func (m model) themeBrowserDividerX() int {
	left, _ := m.themeBrowserColumnWidths()
	return m.themeBrowserContentStartX() + left
}

func (m model) themeBrowserDividerContains(x, y int) bool {
	return m.themesOpen &&
		x == m.themeBrowserDividerX() &&
		y >= 2 && y < 1+m.messageHeight()
}

func (m *model) setThemeBrowserDivider(x int) {
	columns := max(1, m.chatInnerWidth(m.width)-1)
	minLeft, maxLeft := themeBrowserLeftBounds(columns)
	m.themeLeftWidth = min(max(x-m.themeBrowserContentStartX(), minLeft), maxLeft)
	m.clampThemeDetailsScroll()
}

// themeBrowserListIndexAt maps a click in the left column to its selected
// theme. The one-cell divider separates it from the details column.
func (m model) themeBrowserListIndexAt(x, y int) (int, bool) {
	leftWidth, _ := m.themeBrowserColumnWidths()
	leftStartX := m.themeBrowserContentStartX()
	firstRowY := 4 // header, outer frame, title, separator
	if x < leftStartX || x >= leftStartX+leftWidth || y < firstRowY ||
		(!m.cfg.HideScrollbars && x == leftStartX+leftWidth-1) {
		return 0, false
	}
	index := m.themeScroll + y - firstRowY
	if index < 0 || index >= len(m.themeEntries) || y >= firstRowY+m.themeVisibleRows() {
		return 0, false
	}
	return index, true
}

// Details scrolling is independent of theme selection. The rail is permanent;
// the thumb indicates overflow and movement within the content.
func (m model) themeDetailsOverflow() bool {
	_, width := m.themeBrowserColumnWidths()
	height := max(1, m.messageHeight())
	// Measure using the scrollbar width so wrapping is stable once visible.
	return len(m.themeDetailsRows(max(1,width-m.scrollbarColumns()))) > height
}

func (m model) maxThemeDetailsScroll() int {
	_, width := m.themeBrowserColumnWidths()
	if !m.themeDetailsOverflow() {
		return 0
	}
	return max(0, len(m.themeDetailsRows(max(1,width-m.scrollbarColumns())))-max(1,m.messageHeight()))
}

func (m *model) clampThemeDetailsScroll() {
	m.themeDetailsScroll = min(max(0,m.themeDetailsScroll),m.maxThemeDetailsScroll())
}

func (m model) themeListOverflow() bool {
	return len(m.themeEntries) > m.themeVisibleRows()
}

// The theme panes use the same arrow, thumb and track geometry as the
// chat/splash scrollbars. The rail stays visible even when scrolling is not
// necessary; the thumb appears only when content exceeds the viewport.
type themeScrollPane int

const (
	themeListPane themeScrollPane = iota
	themeDetailsPane
)

type themeScrollbarHoldMsg struct {
	pane themeScrollPane
	generation int
}

func (m model) themeScrollbarGeometry(pane themeScrollPane) (top, thumbHeight, trackHeight int) {
	visible, total, offset := m.themeScrollbarDimensions(pane)
	trackHeight = max(1, visible-2)
	if total <= visible {
		return 0, trackHeight, trackHeight
	}
	thumbHeight = min(trackHeight,max(1,visible*trackHeight/total))
	maxTop := trackHeight-thumbHeight
	top = scaleScrollbarPosition(offset,max(0,total-visible),maxTop)
	return
}

func (m model) themeScrollbarDimensions(pane themeScrollPane) (visible,total,offset int) {
	if pane == themeListPane {
		return m.themeVisibleRows(),len(m.themeEntries),m.themeScroll
	}
	_,width := m.themeBrowserColumnWidths()
	return max(1,m.messageHeight()),len(m.themeDetailsRows(max(1,width-m.scrollbarColumns()))),m.themeDetailsScroll
}

func (m *model) setThemeScrollFromThumbTop(pane themeScrollPane, top int) {
	_,thumbHeight,trackHeight := m.themeScrollbarGeometry(pane)
	maxTop := max(0,trackHeight-thumbHeight)
	top = min(max(0,top),maxTop)
	visible,total,_ := m.themeScrollbarDimensions(pane)
	scroll := 0
	if maxTop > 0 {
		scroll = scaleScrollbarPosition(top,maxTop,max(0,total-visible))
	}
	if pane == themeListPane {
		m.themeScroll = scroll
		m.themeScroll = min(max(0,m.themeScroll),max(0,len(m.themeEntries)-m.themeVisibleRows()))
		// The list remains navigable independently of the active entry.
		// Clicking on a visible row still chooses the theme.
		return
	}
	m.themeDetailsScroll = scroll
	m.clampThemeDetailsScroll()
}

func (m *model) setThemeScrollFromTrack(pane themeScrollPane, trackPosition int) {
	_,thumbHeight,trackHeight := m.themeScrollbarGeometry(pane)
	trackPosition = min(max(0,trackPosition),max(0,trackHeight-1))
	m.setThemeScrollFromThumbTop(pane,trackPosition-thumbHeight/2)
}

func (m model) themeScrollbarHoldCmd(pane themeScrollPane, generation int) tea.Cmd {
	return tea.Tick(120*time.Millisecond,func(time.Time) tea.Msg {
		return themeScrollbarHoldMsg{pane:pane,generation:generation}
	})
}

func (m *model) scrollThemeList(delta int) {
	m.themeScroll = min(max(0,m.themeScroll+delta),max(0,len(m.themeEntries)-m.themeVisibleRows()))
}

func (m *model) scrollThemePane(pane themeScrollPane,delta int) {
	if pane == themeListPane {
		m.scrollThemeList(delta)
	} else {
		m.scrollThemeDetails(delta)
	}
}

func (m model) themeScrollbarGlyph(pane themeScrollPane,row int) string {
	visible,total,_ := m.themeScrollbarDimensions(pane)
	if row == 0 {
		return "^"
	}
	if row == visible-1 {
		return "v"
	}
	thumbTop,thumbHeight,trackHeight := m.themeScrollbarGeometry(pane)
	pos := row-1
	if pos >= trackHeight {
		return " "
	}
	if total > visible && pos >= thumbTop && pos < thumbTop+thumbHeight {
		return "█"
	}
	return "│"
}

func (m model) themeScrollbarRow(content string,width int,pane themeScrollPane,row int) string {
	bg := lipgloss.Color(m.cfg.Theme.Background)
	glyph := m.themeScrollbarGlyph(pane,row)
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.cfg.Theme.BorderColor)).
		Background(bg)
	return fitThemeRowWithBackground(content,max(0,width-m.scrollbarColumns()),bg)+m.renderScrollbarGlyph(style,glyph)
}

func (m model) themeListScrollbarContains(x,y int) bool {
	left,_ := m.themeBrowserColumnWidths()
	return !m.cfg.HideScrollbars && m.themesOpen && x == m.themeBrowserContentStartX()+left-1 &&
		y >= 4 && y < 4+m.themeVisibleRows()
}

func (m model) themeDetailsScrollbarContains(x,y int) bool {
	_,right := m.themeBrowserColumnWidths()
	return !m.cfg.HideScrollbars && m.themesOpen && x == m.themeBrowserDividerX()+right &&
		y >= 2 && y < 2+max(1,m.messageHeight())
}

func (m *model) stopThemeScrollbarHold(pane themeScrollPane) {
	if pane == themeListPane {
		m.themeListScrollbarHoldDirection = 0
		m.themeListScrollbarHoldGeneration++
	} else {
		m.themeDetailsScrollbarHoldDirection = 0
		m.themeDetailsScrollbarHoldGeneration++
	}
}

func (m *model) stopThemeScrollbarInteractions() {
	m.themeListScrollDragging = false
	m.themeDetailsScrollDragging = false
	m.stopThemeScrollbarHold(themeListPane)
	m.stopThemeScrollbarHold(themeDetailsPane)
}

func (m *model) handleThemeScrollbarClick(pane themeScrollPane,y int) tea.Cmd {
	visible,total,_ := m.themeScrollbarDimensions(pane)
	if total <= visible {
		return nil
	}
	topY := 4
	if pane == themeDetailsPane {
		topY = 2
	}
	bottomY := topY+visible-1
	switch {
	case y == topY, y == bottomY:
		direction := 1
		if y == topY {
			direction = -1
		}
		if pane == themeListPane {
			m.themeListScrollbarHoldDirection = direction
			m.themeListScrollbarHoldGeneration++
			m.scrollThemePane(pane,direction*3)
			return m.themeScrollbarHoldCmd(pane,m.themeListScrollbarHoldGeneration)
		}
		m.themeDetailsScrollbarHoldDirection = direction
		m.themeDetailsScrollbarHoldGeneration++
		m.scrollThemePane(pane,direction*3)
		return m.themeScrollbarHoldCmd(pane,m.themeDetailsScrollbarHoldGeneration)
	default:
		top,thumbHeight,_ := m.themeScrollbarGeometry(pane)
		position := y-topY-1
		if position >= top && position < top+thumbHeight {
			if pane == themeListPane {
				m.themeListScrollDragging = true
				m.themeListScrollDragOffset = position-top
			} else {
				m.themeDetailsScrollDragging = true
				m.themeDetailsScrollDragOffset = position-top
			}
			return nil
		}
		m.setThemeScrollFromTrack(pane,position)
		return nil
	}
}

func (m *model) scrollThemeDetails(delta int) {
	m.themeDetailsScroll += delta
	m.clampThemeDetailsScroll()
}

// renderThemeBrowser uses the chat frame as its only border. The two columns
// are aligned by a single, draggable divider. Browsing remains preview-only;
// Ctrl+T explicitly applies the selected preset.
func (m model) renderThemeBrowser() string {
	leftWidth, rightWidth := m.themeBrowserColumnWidths()
	contentHeight := max(1, m.messageHeight())
	bg := lipgloss.Color(m.cfg.Theme.Background)
	accentBG := lipgloss.Color(m.cfg.Theme.AccentColor)
	border := lipgloss.Color(m.cfg.Theme.BorderColor)

	leftRows := make([]string, 0, contentHeight)
	header := m.styles.accent.Render("THEMES")
	createLabel := themeCreateButtonLabel
	if m.themePacking {
		createLabel = ""
	}
	create := m.styles.accent.Render(createLabel)
	headerGap := max(1, leftWidth-lipgloss.Width(header)-lipgloss.Width(create))
	headerFill := lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", headerGap))
	leftRows = append(leftRows, fitThemeRowWithBackground(header+headerFill+create, leftWidth, bg))
	leftRows = append(leftRows, m.styles.system.Render(strings.Repeat("─", leftWidth)))

	visible := m.themeVisibleRows()
	for row := 0; row < visible; row++ {
		index := m.themeScroll + row
		if index >= len(m.themeEntries) {
			leftRows = append(leftRows, "")
			continue
		}
		entry := m.themeEntries[index]
		label := entry.Preset.Name
		if entry.Preset.Colors == m.cfg.Theme && m.themeIncoming == nil {
			label += "  *"
		}
		marker := " "
		if m.themePacking && m.themePackSelected[themePackSelectionKey(entry)] {
			marker = "#"
		}
		if index == m.themeSelected {
			label = "›" + marker + " " + label
			selectedBG := accentBG
			style := lipgloss.NewStyle().Foreground(bg).Background(accentBG).Bold(true)
			if m.themePacking && !themeEntryEditable(entry) {
				selectedBG = bg
				style = lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.MutedTextColor)).Background(bg)
			}
			leftRows = append(leftRows, fitThemeRowWithBackground(style.Render(truncateANSI(label, leftWidth)), leftWidth, selectedBG))
		} else {
			label = " " + marker + " " + label
			foreground := m.cfg.Theme.TextColor
			if m.themePacking && !themeEntryEditable(entry) {
				foreground = m.cfg.Theme.MutedTextColor
			}
			style := lipgloss.NewStyle().Foreground(lipgloss.Color(foreground)).Background(bg)
			leftRows = append(leftRows, fitThemeRowWithBackground(style.Render(truncateANSI(label, leftWidth)), leftWidth, bg))
		}
	}
	leftRows = fitThemeRows(leftRows, contentHeight, leftWidth, bg)
	for row := 2; row < len(leftRows); row++ {
		leftRows[row] = m.themeScrollbarRow(leftRows[row],leftWidth,themeListPane,row-2)
	}

	detailWidth := max(1,rightWidth-m.scrollbarColumns())
	details := m.themeDetailsRows(detailWidth)
	detailsScroll := min(max(0,m.themeDetailsScroll),max(0,len(details)-contentHeight))
	rightRows := fitThemeRows(details[detailsScroll:],contentHeight,rightWidth,bg)
	for row := range rightRows {
		rightRows[row] = m.themeScrollbarRow(rightRows[row],rightWidth,themeDetailsPane,row)
	}

	dividerStyle := lipgloss.NewStyle().Foreground(border).Background(bg)
	dividerRows := make([]string, contentHeight)
	for i := range dividerRows {
		dividerRows[i] = dividerStyle.Render("│")
	}
	content := lipgloss.JoinHorizontal(
		lipgloss.Top,
		strings.Join(leftRows, "\n"),
		strings.Join(dividerRows, "\n"),
		strings.Join(rightRows, "\n"),
	)
	return m.chatBorderStyle().Width(m.width).Height(m.messageHeight()).Render(content)
}

func fitThemeRows(rows []string, height, width int, background ...color.Color) []string {
	if len(rows) > height {
		rows = rows[:height]
	}
	for len(rows) < height {
		rows = append(rows, "")
	}
	for i := range rows {
		if len(background) > 0 {
			rows[i] = fitThemeRowWithBackground(rows[i], width, background[0])
		} else {
			rows[i] = fitThemeRow(rows[i], width)
		}
	}
	return rows
}

func fitThemeRow(line string, width int) string {
	return fitThemeRowWithBackground(line, width, nil)
}

func fitThemeRowWithBackground(line string, width int, background color.Color) string {
	line = truncateANSI(line, width)
	padding := max(0, width-lipgloss.Width(line))
	if padding > 0 {
		spaces := strings.Repeat(" ", padding)
		if background != nil {
			spaces = lipgloss.NewStyle().Background(background).Render(spaces)
		}
		line += spaces
	}
	return line
}

const (
	themeCreateButtonLabel = "[+]"
	themePackButtonLabel = "[PACK]"
	themePackConfirmLabel = "[CONFIRM]"
	themeCloneButtonLabel  = "[CLONE]"
	themeSaveButtonLabel   = "[SAVE]"
	themeApplyButtonLabel  = "[APPLY]"
	themeShareButtonLabel = "[SHARE]"
	themeShareConfirmButtonLabel = "[CONFIRM]"
	themeShareCancelButtonLabel = "[CANCEL]"
	themeInstallButtonLabel = "[INSTALL]"
	themeCloseButtonLabel = "[CLOSE]"
	themePaletteFirstRow   = 5
	themePaletteColorCount = 8
)

func (m model) themeDescriptionHeaderRow() int {
	return themePaletteFirstRow + themePaletteColorCount + 1
}

func (m model) themeDescriptionTextStartRow() int {
	return m.themeDescriptionHeaderRow() + 1
}

func wrapThemeDescription(description string, width int) []string {
	description = strings.TrimSpace(description)
	if description == "" {
		description = "No description yet · click to add"
	}
	width = max(1, width)
	return strings.Split(lipgloss.NewStyle().Width(width).Render(description), "\n")
}

func (m model) themeDescriptionLines(width int) []string {
	if m.themeIncoming != nil { return wrapThemeDescription(m.themeIncoming.Description,width) }
	entry, ok := m.selectedThemeEntry()
	if !ok {
		return []string{"No description yet · click to add"}
	}
	return wrapThemeDescription(entry.Preset.Description, width)
}

func (m model) themeActionButtonRowForWidth(width int) int {
	return m.themeDescriptionTextStartRow() + len(m.themeDescriptionLines(width)) + 1
}

// Keep the no-argument helper for one-line description layout tests.
// Runtime hitboxes use themeActionButtonRowForWidth so wrapped descriptions
// never overlap the action buttons.
func themeActionButtonRow() int {
	return themePaletteFirstRow + themePaletteColorCount + 4
}

func themeCloneButtonRow() int { return themeActionButtonRow() }
func themeSaveButtonRow() int  { return themeActionButtonRow() }
func themeApplyButtonRow() int { return themeActionButtonRow() }

func (m model) themeApplyButtonRowIndex() int {
	_, rightWidth := m.themeBrowserColumnWidths()
	rightWidth-=m.scrollbarColumns()
	return m.themeActionButtonRowForWidth(rightWidth)-m.themeDetailsScroll
}

type themeActionBounds struct {
	Label string
	Start int
	End   int
}

func themeActionButtonLayout(width int, dirty bool) []themeActionBounds {
	return themeActionButtonLayoutForMode(width,dirty, false, "", false)
}

// mode: "incoming" presents a received theme, "confirm" prompts the sender;
// normal custom themes offer Share alongside Clone and Apply.
func themeActionButtonLayoutForMode(width int, dirty bool, custom bool, mode string, connected bool) []themeActionBounds {
	labels := []string{themeCloneButtonLabel}
	if mode == "incoming" {
		labels = []string{themeInstallButtonLabel, themeCloseButtonLabel}
	} else if mode == "confirm" {
		labels = []string{themeShareConfirmButtonLabel, themeShareCancelButtonLabel}
	} else {
		if custom && connected && !dirty { labels = append(labels, themeShareButtonLabel) }

	if dirty {
		labels = append(labels, themeSaveButtonLabel)
	}
	labels = append(labels, themeApplyButtonLabel)
	}

	gap := 2
	total := 0
	for _, label := range labels {
		total += lipgloss.Width(label)
	}
	total += gap * (len(labels) - 1)
	if total > width {
		gap = 1
		total -= len(labels) - 1
	}
	if total > width {
		gap = 0
		total -= len(labels) - 1
	}
	if total > width {
		// Do not let the optional Share action hide the established Clone
		// and Apply controls on narrow terminals.
		if mode == "" && custom && connected && !dirty {
			return themeActionButtonLayoutForMode(width,dirty,false,mode,connected)
		}
		return nil
	}

	cursor := 0
	buttons := make([]themeActionBounds, 0, len(labels))
	for i, label := range labels {
		end := cursor + lipgloss.Width(label)
		buttons = append(buttons, themeActionBounds{Label: label, Start: cursor, End: end})
		cursor = end + gap
		if i == len(labels)-1 {
			break
		}
	}
	return buttons
}

func themeActionButtonBounds(width int, label string, dirty bool) (int, int, bool) {
	for _, bounds := range themeActionButtonLayout(width, dirty) {
		if bounds.Label == label {
			return bounds.Start, bounds.End, true
		}
	}
	return 0, 0, false
}

func themeActionButtonsRow(width int, dirty bool, background, accent string) string {
	return themeActionButtonsRowForMode(width,dirty,background,accent,false,"",false)
}

func themeActionButtonsRowForMode(width int, dirty bool, background, accent string, custom bool, mode string, connected bool) string {
	bg := lipgloss.Color(background)
	fill := lipgloss.NewStyle().Background(bg)
	text := lipgloss.NewStyle().
		Foreground(lipgloss.Color(accent)).
		Background(bg)

	buttons := themeActionButtonLayoutForMode(width,dirty,custom,mode,connected)
	var row strings.Builder
	cursor := 0
	for _, button := range buttons {
		if button.Start > cursor {
			row.WriteString(fill.Render(strings.Repeat(" ", button.Start-cursor)))
		}
		row.WriteString(text.Render(button.Label))
		cursor = button.End
	}
	if cursor < width {
		row.WriteString(fill.Render(strings.Repeat(" ", width-cursor)))
	}
	return fitThemeRowWithBackground(row.String(), width, bg)
}

func (m model) themeActionButtonContains(label string, x, y int) bool {
	if !m.themesOpen || m.themePacking || m.themeError != "" || (len(m.themeEntries) == 0 && m.themeIncoming == nil) {
		return false
	}
	leftWidth, rightWidth := m.themeBrowserColumnWidths()
	rightWidth--
	actionRow := m.themeActionButtonRowForWidth(rightWidth)
	if y != 2+actionRow-m.themeDetailsScroll || y < 2 || y >= 2+max(1, m.messageHeight()) {
		return false
	}
	rightStartX := m.themeBrowserContentStartX() + leftWidth + 1
	mode := ""
	if m.themeIncoming != nil { mode = "incoming" } else if m.themeShareConfirm { mode = "confirm" }
	entry, _ := m.selectedThemeEntry()
	buttons := themeActionButtonLayoutForMode(rightWidth,m.themeDirty,themeEntryEditable(entry),mode,m.connected)
	start,end,ok := 0,0,false
	for _, button := range buttons { if button.Label == label {start,end,ok=button.Start,button.End,true;break} }
	if !ok {
		return false
	}
	return x >= rightStartX+start && x < rightStartX+end
}

func (m model) themeShareButtonContains(x,y int) bool {return m.themeActionButtonContains(themeShareButtonLabel,x,y)}
func (m model) themeShareConfirmButtonContains(x,y int) bool {return m.themeActionButtonContains(themeShareConfirmButtonLabel,x,y)}
func (m model) themeShareCancelButtonContains(x,y int) bool {return m.themeActionButtonContains(themeShareCancelButtonLabel,x,y)}
func (m model) themeInstallButtonContains(x,y int) bool {return m.themeActionButtonContains(themeInstallButtonLabel,x,y)}
func (m model) themeCloseButtonContains(x,y int) bool {return m.themeActionButtonContains(themeCloseButtonLabel,x,y)}

func (m model) themeApplyButtonContains(x, y int) bool {
	return m.themeActionButtonContains(themeApplyButtonLabel, x, y)
}

func (m model) themeCloneButtonContains(x, y int) bool {
	return m.themeActionButtonContains(themeCloneButtonLabel, x, y)
}

func (m model) themeSaveButtonContains(x, y int) bool {
	return m.themeActionButtonContains(themeSaveButtonLabel, x, y)
}

func (m model) themeCreateButtonContains(x, y int) bool {
	if !m.themesOpen || m.themePacking || m.themeError != "" || y != 2 {
		return false
	}
	leftWidth, _ := m.themeBrowserColumnWidths()
	leftStartX := m.themeBrowserContentStartX()
	buttonStartX := leftStartX + leftWidth - lipgloss.Width(themeCreateButtonLabel)
	return x >= buttonStartX && x < leftStartX+leftWidth
}

func (m model) themePackButtonContains(x, y int) bool {
	if !m.themesOpen || m.themeError != "" || m.themeDirty || m.themeEditField != "" ||
		m.themePackNaming || y != 2-m.themeDetailsScroll {
		return false
	}
	if !m.themePacking {
		entry, ok := m.selectedThemeEntry()
		if !ok || !themeEntryEditable(entry) {
			return false
		}
	}
	_, rightWidth := m.themeBrowserColumnWidths()
	rightWidth--
	label := themePackButtonLabel
	if m.themePacking {
		label = themePackConfirmLabel
	}
	if rightWidth < lipgloss.Width(label)+2 {
		return false
	}
	leftWidth, _ := m.themeBrowserColumnWidths()
	rightStart := m.themeBrowserContentStartX() + leftWidth + 1
	return x >= rightStart+rightWidth-lipgloss.Width(label) && x < rightStart+rightWidth
}

func (m model) themeNameContains(x, y int) bool {
	if !m.themesOpen || m.themePacking || m.themeError != "" || len(m.themeEntries) == 0 || y != 2-m.themeDetailsScroll {
		return false
	}
	entry := m.themeEntries[min(max(0, m.themeSelected), len(m.themeEntries)-1)]
	if !themeEntryEditable(entry) {
		return false
	}
	leftWidth, rightWidth := m.themeBrowserColumnWidths()
	rightWidth--
	rightStartX := m.themeBrowserContentStartX() + leftWidth + 1
	titleWidth := lipgloss.Width(entry.Preset.Name + "  ✎")
	titleWidth = min(titleWidth, rightWidth)
	return x >= rightStartX && x < rightStartX+titleWidth
}

func (m model) themeDescriptionContains(x, y int) bool {
	if !m.themesOpen || m.themePacking || m.themeError != "" || len(m.themeEntries) == 0 {
		return false
	}
	leftWidth, rightWidth := m.themeBrowserColumnWidths()
	rightStartX := m.themeBrowserContentStartX() + leftWidth + 1
	if x < rightStartX || x >= rightStartX+rightWidth ||
		(!m.cfg.HideScrollbars && x == rightStartX+rightWidth-1) {
		return false
	}
	if y < 2 || y >= 2+max(1,m.messageHeight()) {
		return false
	}
	row := y - 2 + m.themeDetailsScroll
	rightWidth--
	return row >= m.themeDescriptionHeaderRow() &&
		row < m.themeDescriptionTextStartRow()+len(m.themeDescriptionLines(rightWidth))
}

func (m model) themeColorFieldAt(x, y int) (string, bool) {
	if !m.themesOpen || m.themeError != "" || len(m.themeEntries) == 0 {
		return "", false
	}
	leftWidth, rightWidth := m.themeBrowserColumnWidths()
	rightStartX := m.themeBrowserContentStartX() + leftWidth + 1
	if x < rightStartX || x >= rightStartX+rightWidth ||
		(!m.cfg.HideScrollbars && x == rightStartX+rightWidth-1) {
		return "", false
	}
	if y < 2 || y >= 2+max(1,m.messageHeight()) {
		return "", false
	}
	colorIndex := y - 2 + m.themeDetailsScroll - themePaletteFirstRow
	if colorIndex < 0 || colorIndex >= themePaletteColorCount {
		return "", false
	}
	fields := []string{
		"background",
		"text_color",
		"border_color",
		"accent_color",
		"hover_text_color",
		"muted_text_color",
		"mention_background_color",
		"selection_background_color",
	}
	return fields[colorIndex], true
}

func (m model) themeDetailsTitleRow(width int, title, button string) string {
	bg := lipgloss.Color(m.cfg.Theme.Background)
	if button == "" || lipgloss.Width(button)+2 > width {
		return m.styles.accent.Render(truncateANSI(title, width))
	}
	displayTitle := truncateANSI(title, width-lipgloss.Width(button)-1)
	gap := width-lipgloss.Width(displayTitle)-lipgloss.Width(button)
	return m.styles.accent.Render(displayTitle)+
		lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gap))+
		m.styles.accent.Render(button)
}

func (m model) themeDetailsRows(width int) []string {
	if m.themePacking {
		heading := "CREATE PACK"
		button := themePackConfirmLabel
		if m.themePackNaming {
			heading = "NAME PACK"
			button = ""
		}
		title := m.themeDetailsTitleRow(width, heading, button)
		rows := []string{
			title,
			"",
			m.styles.system.Render(fmt.Sprintf("%d themes selected", len(m.themePackSelected))),
			"",
			m.styles.system.Render("Space or click: toggle #"),
			m.styles.system.Render("Default themes cannot be packed."),
		}
		if m.themePackNaming {
			rows = append(rows, "", m.styles.accent.Render("Enter pack name in the composer."), m.styles.system.Render("Enter: save pack · Esc: cancel"))
		} else {
			rows = append(rows, "", m.styles.accent.Render("Select custom themes; click [CONFIRM] to name and save."), m.styles.system.Render("Esc: cancel packing"))
		}
		if m.themeEditError != "" {
			rows = append(rows, "", m.styles.accent.Render("PACKING ERROR"))
			for _, line := range wrapThemeDescription(m.themeEditError, width) {
				rows = append(rows, m.styles.system.Render(line))
			}
			rows = append(rows, m.styles.system.Render("Correct the issue and press Enter to retry, or Esc to cancel."))
		}
		return rows
	}
	if m.themeError != "" {
		return []string{m.styles.accent.Render("THEME LIBRARY"), "", m.styles.system.Render(truncateANSI(m.themeError, width))}
	}
	if len(m.themeEntries) == 0 && m.themeIncoming == nil {
		return []string{m.styles.accent.Render("THEME DETAILS"), "", "No themes were found."}
	}
	entry := themeListEntry{}
	if len(m.themeEntries) > 0 {entry = m.themeEntries[min(max(0, m.themeSelected), len(m.themeEntries)-1)]}
	if m.themeIncoming != nil {entry = themeListEntry{Preset:*m.themeIncoming,PackName:"Received from "+m.themeIncomingSender}}
	preset := entry.Preset
	editable := themeEntryEditable(entry) && m.themeIncoming == nil && !m.themeShareConfirm
	title := preset.Name
	description := "Built-in · read-only · clone to edit or share"
	if editable {
		title += "  ✎"
		description = "Custom theme · click name or a color to edit"
	}
	state := "Preview only · " + description
	if m.themeIncoming != nil {state="Received from "+terminalSafeText(m.themeIncomingSender)+" · Preview only · install to keep"}
	if m.themeShareConfirm {state="Share this custom theme with everyone in the room?"}
	if preset.Colors == m.cfg.Theme && m.themeIncoming == nil && !m.themeShareConfirm {
		if editable {
			state = "✓ Active custom theme"
		} else {
			state = "✓ Active built-in theme · read-only"
		}
	}
	if m.themeEditField != "" {
		state = "Editing " + themeFieldLabel(m.themeEditField) + " · Enter confirms · Esc cancels"
	}
	if m.themeDirty && m.themeEditField == "" {
		state = "Unsaved changes · save before applying"
	}
	if m.themeEditError != "" {
		state = truncateANSI(m.themeEditError, width)
	}
	paletteHeader := "COLOR PALETTE"
	descriptionHeader := "DESCRIPTION"
	if editable {
		paletteHeader += " · click a row to edit"
		descriptionHeader += " · click to edit"
	}
	packRow := ""
	if entry.ThemeCount > 1 || strings.HasPrefix(strings.ToLower(entry.FileName), "pack-") {
		packRow = m.styles.system.Render("Pack: " + entry.PackName)
	}
	headerButton := ""
	if editable && !m.themeDirty && m.themeEditField == "" {
		headerButton = themePackButtonLabel
	}
	rows := []string{
		m.themeDetailsTitleRow(width, title, headerButton),
		packRow,
		m.styles.system.Render(state),
		"",
		m.styles.accent.Render(paletteHeader),
	}
	colors := []struct{ field, label, value string }{
		{"background", "Background", preset.Colors.Background},
		{"text_color", "Main text", preset.Colors.TextColor},
		{"border_color", "Borders", preset.Colors.BorderColor},
		{"accent_color", "Accent", preset.Colors.AccentColor},
		{"hover_text_color", "Hover text", preset.Colors.HoverTextColor},
		{"muted_text_color", "Muted text", preset.Colors.MutedTextColor},
		{"mention_background_color", "Mention highlight", preset.Colors.MentionBackgroundColor},
		{"selection_background_color", "Composer selection", preset.Colors.SelectionBackgroundColor},
	}
	for _, color := range colors {
		swatch := lipgloss.NewStyle().
			Background(lipgloss.Color(color.value)).
			Render("  ")
		paletteStyle := m.styles.app
		if m.themeEditField == color.field {
			paletteStyle = m.styles.accent
		}
		paletteText := paletteStyle.Render(fmt.Sprintf(" %-20s %s", color.label, color.value))
		rows = append(rows, swatch+paletteText)
	}
	rows = append(rows, "")
	rows = append(rows, m.styles.accent.Render(descriptionHeader))
	for _, line := range wrapThemeDescription(preset.Description, width) {
		rows = append(rows, m.styles.system.Render(line))
	}
	rows = append(rows, "")
	mode := ""
	if m.themeIncoming != nil {mode="incoming"} else if m.themeShareConfirm {mode="confirm"}
	rows = append(rows, themeActionButtonsRowForMode(width,m.themeDirty,m.cfg.Theme.Background,m.cfg.Theme.AccentColor,themeEntryEditable(entry),mode,m.connected))
	return rows
}

// applySelectedTheme commits the selected preset, then refreshes all live UI
// styles without rebuilding the model or disturbing the current composer.
func (m *model) applySelectedTheme() {
	if m.themeIncoming != nil || m.themeShareConfirm { return }
	if len(m.themeEntries) == 0 {
		return
	}
	if m.themeDirty || m.themeEditField != "" {
		m.themeEditError = "Save or finish the current theme edits before applying them."
		return
	}
	entry := m.themeEntries[min(max(0, m.themeSelected), len(m.themeEntries)-1)]
	if err := applyThemePreset(&m.cfg, entry.Preset); err != nil {
		m.themeError = err.Error()
		return
	}
	m.themeError = ""
	m.themeEditError = ""
	m.refreshThemeStyles()
	m.rebuildMessageCache()
}

// Refresh the active palette without replacing the composer or its draft.
func (m *model) refreshThemeStyles(){
	m.styles = makeStyles(m.cfg.Theme)

	bg := lipgloss.Color(m.cfg.Theme.Background)
	text := lipgloss.Color(m.cfg.Theme.TextColor)
	base := lipgloss.NewStyle().Foreground(text).Background(bg)
	selection := lipgloss.NewStyle().Background(lipgloss.Color(m.cfg.Theme.SelectionBackgroundColor))
	inputStyles := m.input.Styles()
	inputStyles.Focused.Base = base
	inputStyles.Blurred.Base = base
	inputStyles.Focused.CursorLine = base
	inputStyles.Blurred.CursorLine = base
	inputStyles.Focused.EndOfBuffer = base
	inputStyles.Blurred.EndOfBuffer = base
	inputStyles.Focused.Text = base
	inputStyles.Blurred.Text = base
	inputStyles.Focused.Selection = selection
	inputStyles.Blurred.Selection = selection
	placeholder := lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.MutedTextColor)).Background(bg).Faint(false).Bold(false).Italic(false)
	inputStyles.Focused.Placeholder = placeholder
	inputStyles.Blurred.Placeholder = placeholder
	inputStyles.Cursor.Color = lipgloss.Color(m.cfg.Theme.AccentColor)
	m.input.SetStyles(inputStyles)
}
