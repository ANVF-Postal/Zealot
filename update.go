package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// -----------------------------------------------------------------------------
// UI update
// -----------------------------------------------------------------------------

func isThemeApplyShortcut(key tea.KeyPressMsg) bool {
	// Ctrl+T can arrive as a printable key with a Ctrl modifier (enhanced
	// keyboard protocols) or as the legacy ASCII control byte 0x14.
	if key.Mod&tea.ModCtrl != 0 && (key.Code == 't' || key.Code == 'T' || strings.EqualFold(key.Text, "t")) {
		return true
	}
	if key.Code == 20 || key.Text == string(rune(20)) {
		return true
	}
	keystroke := strings.ToLower(key.Keystroke())
	keyString := strings.ToLower(key.String())
	return key.Code == tea.KeyF2 || keystroke == "ctrl+t" || keyString == "ctrl+t"
}

func isThemeSaveShortcut(key tea.KeyPressMsg) bool {
	if (key.Code == 's' || key.Code == 'S') && key.Mod&tea.ModCtrl != 0 {
		return true
	}
	return key.Keystroke() == "ctrl+s" || key.String() == "ctrl+s"
}

func (m model) Update(
	msg tea.Msg,
) (tea.Model, tea.Cmd) {
	if p,ok:=msg.(tea.ColorProfileMsg);ok{return m.handleColorProfile(p)}

	// -------------------------------------------------------------------------
	// Window resize
	// -------------------------------------------------------------------------

	if sizeMsg, ok := msg.(tea.WindowSizeMsg); ok {
		oldWidth := m.width
		m.width = sizeMsg.Width
		m.height = sizeMsg.Height
		if m.inputSelecting {
			m.input.EndSelection()
			m.inputSelecting = false
		}
		m.themeDividerDragging = false
		m.optionsDividerDragging=false
		m.optionsCategoryDragging=false
		m.stopOptionsRails()
		m.stopThemeScrollbarInteractions()
		m.resizeInput()
		if m.longReader != nil { m.prepareLongReader() }
		if oldWidth != m.width || !m.renderCacheValid {
			m.rebuildMessageCache()
		}
		m.clampScroll()
		// The roster's row count can change when the terminal width changes,
		// and its viewport changes when the height changes. Keep the saved
		// offset within the new valid range so clipped names reappear naturally
		// when the window is expanded again.
		m.clampUsersScroll()
		m.clampSplashScroll()
		if m.commandsOpen && oldWidth != m.width { m.cacheCommandsTextRows() }
		m.clampCommandsScroll()
		m.commandsDragging = false
		m.commandsHoldDirection = 0
		m.commandsHoldGeneration++
		m.clampThemeSelection()
		m.clampThemeDetailsScroll()
		if m.optionsOpen {m.clampOptionsScroll()}
		m.splashScrollDragging = false
		m.splashScrollbarHoldDirection = 0
		m.splashScrollbarHoldGeneration++
		m.usersScrollDragging = false
		m.usersScrollbarHoldDirection = 0
		m.usersScrollbarHoldGeneration++

		return m, nil
	}

	// -------------------------------------------------------------------------
	// Network messages
	// -------------------------------------------------------------------------

	if batch, ok := msg.(historyBatchReceivedMsg); ok {
		m.appendMessages(batch.Packets)
		if batch.Complete {
			readyCmd := tea.Tick(750*time.Millisecond, func(time.Time) tea.Msg {
				return notificationsReadyMsg{}
			})
			return m, tea.Batch(readPacket(m.client), readyCmd)
		}
		return m, readPacket(m.client)
	}

	if received, ok := msg.(messageReceivedMsg); ok {
		packet := Packet(received)
		var unreadCmd tea.Cmd
		if m.scroll>0 && (packet.Type=="message" || packet.Type=="whisper_result" || packet.Type=="me") {unreadCmd=m.markUnreadBelow()}

		switch packet.Type {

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
			m.clampUsersScroll()
			m.refreshMentionUsernames()

		case "poll_result":
			m.applyPollSnapshot(packet)

		case "fx_state", "fx_terminal_state":
			m.receiveChatFX(packet)
			if m.fxSalt == 0 { m.fxSalt = uint64(time.Now().UnixNano()) }

		case "message", "system", "me", "letter", "coinflip_result", "random_result", "roll_result", "fortune_result", "whisper_result", "theme_result":
			m.appendMessage(packet)
			m.terminalTrackMessage(packet)
			if (packet.Type == "message" || packet.Type == "whisper_result") && packet.User.Name != m.user.Name {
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
			readyCmd := tea.Tick(750*time.Millisecond, func(time.Time) tea.Msg {
				return notificationsReadyMsg{}
			})
			return m, tea.Batch(readPacket(m.client), readyCmd)
		}

		next := readPacket(m.client)
		var commands []tea.Cmd
		commands = append(commands, next,unreadCmd)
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
		if m.notificationsReady && m.shouldRingBell(packet) {commands=append(commands,terminalBellCmd())}
		if fxCmd := m.ensureChatFXTick(); fxCmd != nil {
			commands = append(commands, fxCmd)
		}
		return m, tea.Batch(commands...)
	}

	if tick, ok := msg.(chatFXTickMsg); ok {
		return m, m.advanceChatFX(tick)
	}

	if _, ok := msg.(usersAnimationMsg); ok {
		m.usersAnimationRunning = false
		m.usersFrame++
		for name, remaining := range m.userActivity {
			if remaining <= 1 {
				delete(m.userActivity, name)
			} else {
				m.userActivity[name] = remaining - 1
			}
		}
		if animationCmd := m.startUsersAnimation(); animationCmd != nil {
			return m, animationCmd
		}
		return m, nil
	}

	if _, ok := msg.(connectionClosedMsg); ok {
		if m.quitting {
			return m, tea.Quit
		}
		m.connected = false
		m.status = "Disconnected"

		return m, nil
	}

	if _, ok := msg.(notificationsReadyMsg); ok {
		m.notificationsReady = true
		return m, nil
	}

	if t,ok:=msg.(longSendConfirmTimeout);ok{if t.generation==m.longSendConfirmGeneration{m.longSendConfirm=false};return m,nil}
	if t,ok:=msg.(unreadFlashTick);ok{if t.generation!=m.unreadFlashGeneration || !m.unreadBelow || m.scroll==0{return m,nil};m.unreadFlashPhase++;if m.unreadFlashPhase<6{return m,unreadFlashCmd(t.generation)};return m,nil}
	if timeoutMsg, ok := msg.(quitConfirmTimeoutMsg); ok {
		if timeoutMsg.generation == m.quitConfirmGeneration {
			m.quitConfirm = false
		}
		return m, nil
	}

	if timeoutMsg, ok := msg.(sendFeedbackTimeoutMsg); ok {
		if timeoutMsg.generation == m.sendFeedbackGeneration {
			m.sendFeedback = false
		}
		return m, nil
	}

	if timeoutMsg, ok := msg.(messageNavigationHighlightTimeoutMsg); ok {
		if timeoutMsg.generation == m.navigationHighlightGeneration {
			previousID := m.highlightedMessageID
			m.highlightedMessageID = ""
			m.restyleMessageRows(previousID)
		}
		return m, nil
	}

	if frameMsg, ok := msg.(mouseMotionFrameMsg); ok {
		if frameMsg.generation == m.mouseMotionFrameGeneration && m.mouseMotion != nil {
			if x, y, known := m.mouseMotion.takeAndRelease(); known {
				m.applyMouseMotion(x, y)
			}
		}
		return m, nil
	}

	if clearMsg, ok := msg.(typingClearMsg); ok {
		if !m.typingTimerPending {
			return m, nil
		}
		remaining := time.Until(m.lastTypingAt.Add(typingClearDelay))
		if clearMsg.generation != m.typingGeneration && remaining > 0 {
			generation := m.typingGeneration
			return m, tea.Tick(remaining, func(time.Time) tea.Msg {
				return typingClearMsg{generation: generation}
			})
		}
		m.typingTimerPending = false
		if m.isTyping {
			m.sendTyping(false)
			m.isTyping = false
			m.typingWhisperTarget = ""
		}
		return m, nil
	}

	// -------------------------------------------------------------------------
	// Scrollbar mouse interaction
	// -------------------------------------------------------------------------

	switch mouse := msg.(type) {
	case tea.MouseClickMsg:
		if m.cfg.DisableMouse{return m,nil}
		m.lastMouseX = mouse.X
		m.lastMouseY = mouse.Y
		m.mousePositionKnown = true
		if m.mouseMotion != nil {
			m.mouseMotion.record(mouse.X, mouse.Y)
		}
		// A click takes priority over any pending passive-hover update. In
		// particular, don't make a header click wait for an old hover timer.
		m.refreshMessageHover()

		if m.optionsOpen && m.longReader == nil && mouse.Button == tea.MouseRight {
			m.optionsRightClick(mouse.X,mouse.Y);return m,nil
		}
		if m.optionsOpen && m.optionsEditField!="" && mouse.Button==tea.MouseLeft && !m.inputSelectionContains(mouse.X,mouse.Y){return m,nil}
		if m.optionsOpen && m.longReader == nil && mouse.Button == tea.MouseLeft {
			if mouse.Y == 0 || (mouse.Y >= 2 && mouse.Y < 2+m.messageHeight()) {
				oldMode:=normalizeColorMode(m.cfg.ColorMode)
				oldHold:=m.optionsRailHoldGeneration
				m.optionsClick(mouse.X, mouse.Y)
				if m.optionsRailHoldDirection!=0 && oldHold!=m.optionsRailHoldGeneration{return m,optionsRailHoldCmd(m.optionsRailHoldGeneration)}
				if oldMode!=normalizeColorMode(m.cfg.ColorMode){return m,m.colorProfileCommand()}
				return m, nil
			}
		}
		// A field edit owns the composer until Enter or Escape completes it.
		// Keep other panel clicks from closing the screen or firing actions.
		if m.themesOpen && (m.themeEditField != "" || m.themePackNaming) && !m.inputSelectionContains(mouse.X, mouse.Y) {
			return m, nil
		}
		if m.themesOpen && m.themeDirty && mouse.Button == tea.MouseLeft && mouse.Y == 0 {
			if !m.confirmThemeDiscard() {
				return m, nil
			}
		}

		// The theme divider is a draggable one-cell splitter between the list
		// and details columns.
		if mouse.Button == tea.MouseLeft && m.themeBrowserDividerContains(mouse.X, mouse.Y) {
			m.themeDividerDragging = true
			m.setThemeBrowserDivider(mouse.X)
			return m, nil
		}
		if mouse.Button == tea.MouseLeft && m.themeListScrollbarContains(mouse.X, mouse.Y) {
			return m,m.handleThemeScrollbarClick(themeListPane,mouse.Y)
		}
		if mouse.Button == tea.MouseLeft && m.themeDetailsScrollbarContains(mouse.X, mouse.Y) {
			return m,m.handleThemeScrollbarClick(themeDetailsPane,mouse.Y)
		}
		if mouse.Button == tea.MouseLeft && m.themeEditField == "" && m.themeIncoming == nil && !m.themeShareConfirm && m.themeApplyButtonContains(mouse.X, mouse.Y) {
			m.applySelectedTheme()
			return m, nil
		}

		// Begin a textarea selection anywhere the composer is visible, including
		// while the splash, theme browser, or users panel is open.
		if mouse.Button == tea.MouseLeft && m.inputSelectionContains(mouse.X, mouse.Y) {
			localX, localY := m.inputSelectionCoordinates(mouse.X, mouse.Y)
			m.input.BeginSelection(localX, localY)
			m.inputSelecting = true
			return m, nil
		}

		// Footer actions occupy the final terminal row. Their hitboxes are
		// calculated by the same layout helper used to render the row.
		if m.statusBarVisible() && mouse.Button == tea.MouseLeft && mouse.Y == m.height-1 {
			_, targets := m.renderStatusBar(m.usersOpen, m.splashOpen && !m.themesOpen && !m.commandsOpen)
			if targets.hasApply && mouse.X >= targets.applyStart && mouse.X < targets.applyEnd {
				m.applySelectedTheme()
				return m, nil
			}
			if targets.hasSend && mouse.X >= targets.sendStart && mouse.X < targets.sendEnd {
				if m.cfg.ConfirmLongSend && m.longComposerDraft() && (!m.longSendConfirm || m.longSendConfirmDraft!=m.input.Value()){
					m.longSendConfirm=true;m.longSendConfirmDraft=m.input.Value();m.longSendConfirmGeneration++;g:=m.longSendConfirmGeneration
					return m,tea.Tick(4*time.Second,func(time.Time)tea.Msg{return longSendConfirmTimeout{g}})
				}
				m.longSendConfirm=false
				m.sendCurrentMessage()
				if m.fxSalt == 0 { m.fxSalt = uint64(time.Now().UnixNano()) }
				fxCmd := m.ensureChatFXTick()
				m.sendFeedback = true
				m.sendFeedbackGeneration++
				generation := m.sendFeedbackGeneration
				feedbackCmd := tea.Tick(350*time.Millisecond, func(time.Time) tea.Msg {
					return sendFeedbackTimeoutMsg{generation: generation}
				})
				return m, tea.Batch(feedbackCmd, fxCmd)
			}
			if targets.hasPageScroll && mouse.X >= targets.pgUpStart && mouse.X < targets.pgUpEnd {
				m.scrollPage(true)
				return m, nil
			}
			if targets.hasPageScroll && mouse.X >= targets.pgDnStart && mouse.X < targets.pgDnEnd {
				m.scrollPage(false)
				return m, nil
			}
			if mouse.X >= targets.quitStart && mouse.X < targets.quitEnd {
				if m.quitConfirm || m.cfg.QuitWithoutConfirm {
					m.quitConfirm = false
					m.quitConfirmGeneration++
					m.sendTyping(false)
					m.quitting = true
					// main closes the socket after Program.Run returns. Closing it
					// here can race the packet reader and briefly render Disconnected.
					return m, tea.Quit
				}
				m.quitConfirm = true
				m.quitConfirmGeneration++
				generation := m.quitConfirmGeneration
				return m, tea.Tick(4*time.Second, func(time.Time) tea.Msg {
					return quitConfirmTimeoutMsg{generation: generation}
				})
			}
		}
		// Reader close control is inside the pane, not in the global
		// header. Let ZEALOT and Online clicks below navigate normally.
		if m.longReader != nil && mouse.Button == tea.MouseLeft &&
			mouse.Y == 2 && mouse.X >= m.longReaderCloseX() &&
			mouse.X < m.longReaderCloseX()+lipgloss.Width("[X]") {
			m.closeLongReader()
			return m, nil
		}
		if (m.usersOpen || m.splashOpen) && mouse.Button == tea.MouseLeft && mouse.Y == 0 && mouse.X >= m.width-lipgloss.Width("[X]") && mouse.X < m.width {
			if m.themeIncoming != nil { m.closeReceivedTheme(); return m,nil }
			if m.themeShareConfirm { m.themeShareConfirm = false; m.themeEditError = "" }
			if m.commandsOpen { m.closeCommandsBrowser(); return m,nil }
			m.usersOpen = false
			m.splashOpen = false
			m.themesOpen = false
			m.usersScrollDragging = false
			m.usersScrollbarHoldDirection = 0
			m.usersScrollbarHoldGeneration++
			m.splashScrollDragging = false
			m.splashScrollbarHoldDirection = 0
			m.splashScrollbarHoldGeneration++
			return m, nil
		}
		if mouse.Button == tea.MouseLeft && mouse.Y == 0 && mouse.X >= 0 && mouse.X < lipgloss.Width("ZEALOT") {
			if m.commandsOpen { m.closeCommandsBrowser(); return m,nil }
			if m.longReader != nil {
				m.closeLongReader()
			}
			if m.themesOpen {
				m.themesOpen = false
				m.splashOpen = true
				m.cycleSplashLogo()
			} else if m.splashOpen {
				m.splashOpen = false
				m.splashScrollDragging = false
				m.splashScrollbarHoldDirection = 0
				m.splashScrollbarHoldGeneration++
			} else {
				m.splashOpen = true
				m.cycleSplashLogo()
				m.usersOpen = false
				m.splashScroll = 0
				m.splashScrollDragging = false
				m.splashScrollbarHoldDirection = 0
				m.splashScrollbarHoldGeneration++
				m.usersScrollDragging = false
				m.usersScrollbarHoldDirection = 0
				m.usersScrollbarHoldGeneration++
				m.scrollDragging = false
				m.scrollbarHoldDirection = 0
				m.scrollbarHoldGeneration++
			}
			return m, nil
		}
		if !m.usersOpen && !m.splashOpen && mouse.Button == tea.MouseLeft && mouse.Y == 0 && mouse.X >= m.width-lipgloss.Width(fmt.Sprintf("Online: %d", m.onlineCount)) && mouse.X < m.width {
			if m.longReader != nil {
				m.closeLongReader()
			}
			m.usersOpen = true
			m.usersScroll = 0
			m.usersScrollDragging = false
			m.usersScrollbarHoldDirection = 0
			m.usersScrollbarHoldGeneration++
			m.scrollDragging = false
			m.scrollbarHoldDirection = 0
			m.scrollbarHoldGeneration++
			// Do not let a slow socket write hold up the UI response to the click.
			sendWhoCmd := func() tea.Msg {
				if m.client != nil {
					_ = m.client.send(Packet{Type: "who", Room: m.room})
				}
				return nil
			}
			if animationCmd := m.startUsersAnimation(); animationCmd != nil {
				return m, tea.Batch(sendWhoCmd, animationCmd)
			}
			return m, sendWhoCmd
		}
		if m.commandsOpen && mouse.Button == tea.MouseLeft {
			// Compact tab navigation is drawn over the folder strip; its
			// hitboxes must take priority over underlying tab artwork.
			if direction := m.commandsNavigationAt(mouse.X, mouse.Y); direction != 0 {
				m.selectCommandsTab(m.commandsTab + direction)
				return m, nil
			}
			if index := m.commandsTabAt(mouse.X,mouse.Y); index>=0 {
				m.selectCommandsTab(index)
				return m,nil
			}
		}
		if mouse.Button == tea.MouseLeft && m.splashOptionsButtonContains(mouse.X, mouse.Y) {
			m.openOptionsBrowser()
			return m, nil
		}
		if m.splashOpen && !m.themesOpen && !m.commandsOpen && mouse.Button == tea.MouseLeft && m.splashLogoContains(mouse.X, mouse.Y) {
			m.cycleSplashLogo()
			return m, nil
		}
		if m.splashOpen && !m.themesOpen && !m.commandsOpen && mouse.Button == tea.MouseLeft && m.splashCommandsButtonContains(mouse.X,mouse.Y) {
			m.openCommandsBrowser()
			return m,nil
		}
		if m.splashOpen && !m.themesOpen && !m.commandsOpen && mouse.Button == tea.MouseLeft && m.splashThemesButtonContains(mouse.X, mouse.Y) {
			m.openThemeBrowser()
			return m, nil
		}
		if m.themesOpen && mouse.Button == tea.MouseLeft {
			if m.themeIncoming != nil {
				if m.themeInstallButtonContains(mouse.X,mouse.Y) {m.installReceivedTheme()}
				if m.themeCloseButtonContains(mouse.X,mouse.Y) {m.closeReceivedTheme()}
				return m,nil
			}
			if m.themeShareConfirm {
				if m.themeShareConfirmButtonContains(mouse.X,mouse.Y) {m.confirmThemeShare()}
				if m.themeShareCancelButtonContains(mouse.X,mouse.Y) {m.themeShareConfirm=false;m.themeEditError=""}
				return m,nil
			}
			if m.themePacking {
				if m.themePackButtonContains(mouse.X, mouse.Y) {
					m.beginThemePackNaming()
					return m, nil
				}
				if index, ok := m.themeBrowserListIndexAt(mouse.X, mouse.Y); ok {
					m.selectThemeEntry(index)
					m.toggleThemePacking(index)
				}
				return m, nil
			}
			if m.themePackButtonContains(mouse.X, mouse.Y) {
				m.beginThemePacking()
				return m, nil
			}
			// While a theme field is being edited, keep clicks from changing
			// selection or triggering actions before the edit is confirmed.
			if m.themeEditField != "" {
				return m, nil
			}
			if m.themeCreateButtonContains(mouse.X, mouse.Y) {
				m.createFreshTheme()
				return m, nil
			}
			if m.themeShareButtonContains(mouse.X,mouse.Y) {m.beginThemeShare();return m,nil}
			if m.themeCloneButtonContains(mouse.X, mouse.Y) {
				m.cloneSelectedTheme()
				return m, nil
			}
			if m.themeSaveButtonContains(mouse.X, mouse.Y) {
				m.saveSelectedThemeEdits()
				return m, nil
			}
			if m.themeApplyButtonContains(mouse.X, mouse.Y) {
				m.applySelectedTheme()
				return m, nil
			}
			if m.themeNameContains(mouse.X, mouse.Y) {
				if entry, ok := m.selectedThemeEntry(); ok && themeEntryEditable(entry) {
					m.beginThemeFieldEdit("name")
				}
				return m, nil
			}
			if m.themeDescriptionContains(mouse.X, mouse.Y) {
				if entry, ok := m.selectedThemeEntry(); ok && themeEntryEditable(entry) {
					m.beginThemeFieldEdit("description")
				}
				return m, nil
			}
			if field, ok := m.themeColorFieldAt(mouse.X, mouse.Y); ok {
				if entry, exists := m.selectedThemeEntry(); exists && themeEntryEditable(entry) {
					m.beginThemeFieldEdit(field)
				}
				return m, nil
			}
			if index, ok := m.themeBrowserListIndexAt(mouse.X, mouse.Y); ok {
				// First click previews a theme; clicking the already-selected
				// entry applies it. Keep pack selection and incoming previews
				// on their dedicated paths above.
				if index == m.themeSelected {
					m.applySelectedTheme()
				} else {
					m.selectThemeEntry(index)
				}
				return m, nil
			}
		}
		if m.usersOpen && mouse.Button == tea.MouseLeft && !m.cfg.HideScrollbars && mouse.X == m.chatScrollbarX() && m.maxUsersScroll() > 0 {
			visible := m.usersPanelHeight()
			firstTrackY := 3
			topArrowY := 2 // aligned with the Online users heading
			bottomArrowY := firstTrackY + visible - 1
			switch {
			case mouse.Y == topArrowY:
				m.usersScrollbarHoldDirection = -1
				m.usersScrollbarHoldGeneration++
				m.usersScroll -= 3
				m.clampUsersScroll()
				return m, m.usersScrollbarHoldCmd(m.usersScrollbarHoldGeneration)
			case mouse.Y == bottomArrowY:
				m.usersScrollbarHoldDirection = 1
				m.usersScrollbarHoldGeneration++
				m.usersScroll += 3
				m.clampUsersScroll()
				return m, m.usersScrollbarHoldCmd(m.usersScrollbarHoldGeneration)
			case mouse.Y > topArrowY && mouse.Y < bottomArrowY:
				top, thumbHeight, _ := m.usersScrollbarThumb()
				trackPosition := mouse.Y - firstTrackY
				if trackPosition >= top && trackPosition < top+thumbHeight {
					m.usersScrollDragging = true
					m.usersScrollDragOffset = trackPosition - top
					return m, nil
				}
				m.setUsersScrollFromTrack(trackPosition)
				return m, nil
			}
		}
		if m.commandsOpen && mouse.Button == tea.MouseLeft && !m.cfg.HideScrollbars && mouse.X == m.chatScrollbarX() && mouse.Y >= 2 && mouse.Y <= 1+m.messageHeight() {
			if m.maxCommandsScroll()==0 { return m,nil }
			top,thumb,track:=m.commandsScrollbarThumb()
			trackY:=min(max(0,mouse.Y-3),track-1)
			switch {
			case mouse.Y==2:
				m.commandsHoldDirection=-1; m.commandsHoldGeneration++; m.commandsScroll-=3
				m.clampCommandsScroll(); return m,m.commandsHoldCmd(m.commandsHoldGeneration)
			case mouse.Y==1+m.messageHeight():
				m.commandsHoldDirection=1; m.commandsHoldGeneration++; m.commandsScroll+=3
				m.clampCommandsScroll(); return m,m.commandsHoldCmd(m.commandsHoldGeneration)
			case mouse.Y>=3 && mouse.Y<1+m.messageHeight() && trackY>=top && trackY<top+thumb:
				m.commandsDragging=true; m.commandsDragOffset=trackY-top; return m,nil
			case mouse.Y>=3 && mouse.Y<1+m.messageHeight():
				m.setCommandsScrollFromTrack(trackY); return m,nil
			}
		}
		if m.splashOpen && mouse.Button == tea.MouseLeft && !m.cfg.HideScrollbars && mouse.X == m.chatScrollbarX() && m.maxSplashScroll() > 0 {
			visible := m.splashPanelHeight()
			firstTrackY := 3
			topArrowY := 2
			bottomArrowY := 1 + visible
			switch {
			case mouse.Y == topArrowY:
				m.splashScrollbarHoldDirection = -1
				m.splashScrollbarHoldGeneration++
				m.splashScroll -= 3
				m.clampSplashScroll()
				return m, m.splashScrollbarHoldCmd(m.splashScrollbarHoldGeneration)
			case mouse.Y == bottomArrowY:
				m.splashScrollbarHoldDirection = 1
				m.splashScrollbarHoldGeneration++
				m.splashScroll += 3
				m.clampSplashScroll()
				return m, m.splashScrollbarHoldCmd(m.splashScrollbarHoldGeneration)
			case mouse.Y > topArrowY && mouse.Y < bottomArrowY:
				top, thumbHeight, _ := m.splashScrollbarThumb()
				trackPosition := mouse.Y - firstTrackY
				if trackPosition >= top && trackPosition < top+thumbHeight {
					m.splashScrollDragging = true
					m.splashScrollDragOffset = trackPosition - top
					return m, nil
				}
				m.setSplashScrollFromTrack(trackPosition)
				return m, nil
			}
		}
		if mouse.Button == tea.MouseLeft && m.longReaderScrollbarContains(mouse.X, mouse.Y) {
			// Match main chat: click arrows to step and hold them to repeat;
			// drag the thumb or jump by clicking anywhere on its track.
			if m.maxLongReaderScroll() == 0 {
				return m, nil
			}
			top, thumbHeight, trackHeight := m.longReaderScrollbarThumb()
			trackY := min(max(0, mouse.Y-3), trackHeight-1)
			switch {
			case mouse.Y == 2:
				m.longReaderScrollbarHoldDirection = -1
				m.longReaderScrollbarHoldGeneration++
				m.longReaderScroll -= 3
				m.clampLongReaderScroll()
				return m, m.longReaderScrollbarHoldCmd(m.longReaderScrollbarHoldGeneration)
			case mouse.Y == 1+m.messageHeight():
				m.longReaderScrollbarHoldDirection = 1
				m.longReaderScrollbarHoldGeneration++
				m.longReaderScroll += 3
				m.clampLongReaderScroll()
				return m, m.longReaderScrollbarHoldCmd(m.longReaderScrollbarHoldGeneration)
			case trackY >= top && trackY < top+thumbHeight:
				m.longReaderDragging = true
				m.longReaderDragOffset = trackY-top
				return m, nil
			default:
				m.setLongReaderScrollFromTrack(trackY)
				return m, nil
			}
		}
		// Reader scrollbar actions take priority over the chat beneath it.
		// Only ignore unrelated pane clicks after its track and arrows
		// have had a chance to handle the event.
		if m.longReader != nil {
			return m, nil
		}
		if !m.usersOpen && !m.splashOpen && mouse.Button==tea.MouseRight && m.scrollbarContains(mouse.X,mouse.Y){
			if mouse.Y==2{m.scroll=m.maxScroll();m.clampScroll();return m,nil}
			if mouse.Y==1+m.messageHeight(){m.scroll=0;m.clampScroll();return m,nil}
		}
		if !m.usersOpen && !m.splashOpen && mouse.Button == tea.MouseLeft && m.scrollbarContains(mouse.X, mouse.Y) && m.maxScroll() > 0 {
			top, thumbHeight, trackHeight := m.scrollbarThumb()
			trackY := mouse.Y - 3 // first draggable track row; arrows occupy y=2 and the final row
			if trackY < 0 { trackY = 0 }
			if trackY >= trackHeight { trackY = trackHeight - 1 }

			switch {
			case mouse.Y == 2:
				m.scrollbarHoldDirection = 1
				m.scrollbarHoldGeneration++
				m.scroll += 3
				m.clampScroll()
				return m, m.scrollbarHoldCmd(m.scrollbarHoldGeneration)
			case mouse.Y == 1+m.messageHeight():
				m.scrollbarHoldDirection = -1
				m.scrollbarHoldGeneration++
				m.scroll -= 3
				m.clampScroll()
				return m, m.scrollbarHoldCmd(m.scrollbarHoldGeneration)
			case trackY >= top && trackY < top+thumbHeight:
				m.scrollDragging = true
				m.scrollDragOffset = trackY - top
				return m, nil
			default:
				m.setScrollFromTrack(trackY)
				return m, nil
			}
		}
		if mouse.Button == tea.MouseLeft {
			if m.usersOpen {
				if username := m.userNameAt(mouse.X, mouse.Y); username != "" {
					return m, m.insertMention(username)
				}
			}
			if !m.usersOpen && !m.splashOpen {
				if shared, ok := m.sharedThemeLinkAt(mouse.X,mouse.Y); ok {m.openReceivedTheme(shared);return m,nil}
				if pollMessageID, option := m.pollOptionAt(mouse.X, mouse.Y); option > 0 {
					if poll, ok := m.messageByID[pollMessageID]; ok && poll.Poll != nil {
						_ = m.client.send(Packet{Type:"poll_vote",Room:m.room,Poll:&PollData{ID:poll.Poll.ID,Choice:option}})
						return m,nil
					}
				}
				if username := m.messageUsernameAt(mouse.X, mouse.Y); username != "" {
					return m, m.insertMention(username)
				}
				if targetID := m.messageLinkAt(mouse.X, mouse.Y); targetID != "" {
					return m, m.navigateToMessage(targetID)
				}
				if id := m.messageIDAt(mouse.X, mouse.Y); id != "" {
					if packet, ok := m.messageByID[id]; ok {
						if packet.Long {
							m.openLongReader(packet)
							return m, nil
						}
						if packet.Spoiler && !m.revealedSpoilers[id] {
							m.revealSpoiler(id)
							return m, nil
						}
					}
					m.beginReply(id)
					return m, nil
				}
			}
		}
		// Mouse clicks outside the composer are fully handled above. Do not
		// feed panel/header clicks into the textarea or adaptive layout code.
		return m, nil

	case tea.MouseMotionMsg:
		if m.cfg.DisableMouse{return m,nil}
		if m.mouseMotion == nil {
			// The production filter owns the shared pointer state. This fallback
			// keeps direct model tests safe when they bypass program filtering.
			m.mouseMotion = &mouseMotionState{}
			m.mouseMotion.record(mouse.X, mouse.Y)
		}
		m.mouseMotionFrameGeneration++
		generation := m.mouseMotionFrameGeneration
		return m, tea.Tick(mouseMotionFrameInterval, func(time.Time) tea.Msg {
			return mouseMotionFrameMsg{generation: generation}
		})

	case tea.MouseReleaseMsg:
		if m.cfg.DisableMouse{return m,nil}
		// Apply the newest coalesced pointer position before ending a drag or
		// text selection, so the final release coordinate is not lost.
		if m.mouseMotion != nil {
			if x, y, known := m.mouseMotion.position(); known {
				m.applyMouseMotion(x, y)
			}
		}
		if m.inputSelecting {
			m.input.EndSelection()
			m.inputSelecting = false
		}
		m.themeDividerDragging = false
		m.optionsDividerDragging=false
		m.optionsCategoryDragging=false
		m.stopOptionsRails()
		m.stopThemeScrollbarInteractions()
		m.splashScrollDragging = false
		m.splashScrollbarHoldDirection = 0
		m.splashScrollbarHoldGeneration++
		m.longReaderDragging = false
		m.longReaderScrollbarHoldDirection = 0
		m.longReaderScrollbarHoldGeneration++
		m.commandsDragging=false
		m.commandsHoldDirection=0
		m.commandsHoldGeneration++
		m.scrollDragging = false
		m.scrollbarHoldDirection = 0
		m.scrollbarHoldGeneration++
		m.usersScrollDragging = false
		m.usersScrollbarHoldDirection = 0
		m.usersScrollbarHoldGeneration++
		return m, nil

	case themeScrollbarHoldMsg:
		if !m.themesOpen {
			return m,nil
		}
		var direction,generation int
		if mouse.pane == themeListPane {
			direction = m.themeListScrollbarHoldDirection
			generation = m.themeListScrollbarHoldGeneration
		} else {
			direction = m.themeDetailsScrollbarHoldDirection
			generation = m.themeDetailsScrollbarHoldGeneration
		}
		if generation != mouse.generation || direction == 0 {
			return m,nil
		}
		before := m.themeScroll
		if mouse.pane == themeDetailsPane {
			before = m.themeDetailsScroll
		}
		m.scrollThemePane(mouse.pane,direction*3)
		after := m.themeScroll
		if mouse.pane == themeDetailsPane {
			after = m.themeDetailsScroll
		}
		if after == before {
			m.stopThemeScrollbarHold(mouse.pane)
			return m,nil
		}
		return m,m.themeScrollbarHoldCmd(mouse.pane,mouse.generation)
	case usersScrollbarHoldMsg:
		if m.usersOpen && mouse.generation == m.usersScrollbarHoldGeneration && m.usersScrollbarHoldDirection != 0 {
			m.usersScroll += m.usersScrollbarHoldDirection * 3
			m.clampUsersScroll()
			if m.usersScroll == 0 || m.usersScroll == m.maxUsersScroll() {
				m.usersScrollbarHoldDirection = 0
				return m, nil
			}
			return m, m.usersScrollbarHoldCmd(mouse.generation)
		}
		return m, nil
	case commandsScrollbarHoldMsg:
		if m.commandsOpen && mouse.generation==m.commandsHoldGeneration && m.commandsHoldDirection!=0 {
			before:=m.commandsScroll
			m.commandsScroll+=m.commandsHoldDirection*3
			m.clampCommandsScroll()
			if before==m.commandsScroll { m.commandsHoldDirection=0; return m,nil }
			return m,m.commandsHoldCmd(mouse.generation)
		}
		return m,nil
	case splashScrollbarHoldMsg:
		if m.splashOpen && mouse.generation == m.splashScrollbarHoldGeneration && m.splashScrollbarHoldDirection != 0 {
			m.splashScroll += m.splashScrollbarHoldDirection * 3
			m.clampSplashScroll()
			if m.splashScroll == 0 || m.splashScroll == m.maxSplashScroll() {
				m.splashScrollbarHoldDirection = 0
				return m, nil
			}
			return m, m.splashScrollbarHoldCmd(mouse.generation)
		}
		return m, nil
	case longReaderScrollbarHoldMsg:
		if m.longReader != nil &&
			mouse.generation == m.longReaderScrollbarHoldGeneration &&
			m.longReaderScrollbarHoldDirection != 0 {
			before := m.longReaderScroll
			m.longReaderScroll += m.longReaderScrollbarHoldDirection * 3
			m.clampLongReaderScroll()
			if m.longReaderScroll == before {
				m.longReaderScrollbarHoldDirection = 0
				return m, nil
			}
			return m, m.longReaderScrollbarHoldCmd(mouse.generation)
		}
		return m, nil
	case optionsRailHoldMsg:
		if m.optionsOpen && mouse.generation==m.optionsRailHoldGeneration && m.optionsRailHoldDirection!=0{
			m.scrollOptionsRail(m.optionsRailHoldPane,m.optionsRailHoldDirection*3)
			return m,optionsRailHoldCmd(mouse.generation)
		}
		return m,nil
	case scrollbarHoldMsg:
		if !m.usersOpen && !m.splashOpen && mouse.generation == m.scrollbarHoldGeneration && m.scrollbarHoldDirection != 0 {
			m.scroll += m.scrollbarHoldDirection * 3
			m.clampScroll()
			if m.scroll == 0 || m.scroll == m.maxScroll() {
				m.scrollbarHoldDirection = 0
				return m, nil
			}
			return m, m.scrollbarHoldCmd(mouse.generation)
		}
		return m, nil
	}

	// -------------------------------------------------------------------------
	// Mouse wheel
	// -------------------------------------------------------------------------

	if mouseMsg, ok := msg.(tea.MouseWheelMsg); ok {
		if m.cfg.DisableMouse{return m,nil}
		step := m.cfg.scrollLines()
		if m.optionsOpen && m.longReader == nil {
			if m.optionsEditField!=""{return m,nil}
			if m.optionsCategoryWheelContains(mouseMsg.X,mouseMsg.Y){
				if mouseMsg.Button==tea.MouseWheelUp{m.scrollOptionsCategories(-step)}else if mouseMsg.Button==tea.MouseWheelDown{m.scrollOptionsCategories(step)}
				return m,nil
			}
			if !m.optionsWheelContains(mouseMsg.X,mouseMsg.Y){return m,nil}
			if mouseMsg.Button == tea.MouseWheelUp { m.scrollOptions(-step) } else if mouseMsg.Button == tea.MouseWheelDown { m.scrollOptions(step) }
			return m, nil
		}
		if m.commandsOpen {
			switch mouseMsg.Button {
			case tea.MouseWheelUp: m.commandsScroll-=step
			case tea.MouseWheelDown: m.commandsScroll+=step
			}
			m.clampCommandsScroll()
			return m,nil
		}
		if m.longReader != nil {
			switch mouseMsg.Button {
			case tea.MouseWheelUp: m.longReaderScroll -= step
			case tea.MouseWheelDown: m.longReaderScroll += step
			}
			m.clampLongReaderScroll()
			return m, nil
		}
		if m.themesOpen {
			delta := 0
			switch mouseMsg.Button {
			case tea.MouseWheelUp:
				delta = -step
			case tea.MouseWheelDown:
				delta = step
			}
			if mouseMsg.X > m.themeBrowserDividerX() {
				m.scrollThemeDetails(delta)
			} else if delta != 0 {
				m.moveThemeSelection(delta)
			}
			return m, nil
		}
		if m.splashOpen {
			switch mouseMsg.Button {
			case tea.MouseWheelUp:
				m.splashScroll -= step
			case tea.MouseWheelDown:
				m.splashScroll += step
			}
			m.clampSplashScroll()
			return m, nil
		}
		if m.usersOpen {
			switch mouseMsg.Button {
			case tea.MouseWheelUp:
				m.usersScroll -= step
			case tea.MouseWheelDown:
				m.usersScroll += step
			}
			m.clampUsersScroll()
			return m, nil
		}
		switch mouseMsg.Button {
		case tea.MouseWheelUp:
			m.scroll += step
			m.clampScroll()
			return m, nil
		case tea.MouseWheelDown:
			m.scroll -= step
			m.clampScroll()
			return m, nil
		}
	}

	// -------------------------------------------------------------------------
	// Keyboard shortcuts
	// -------------------------------------------------------------------------

	handledNewline := false
	previousInputHeight := m.input.Height()

	if keyMsg, ok := msg.(tea.KeyPressMsg); ok {
		if keyMsg.Keystroke() != "tab" {
			m.resetMentionTabCompletion()
		}
		if keyMsg.Keystroke() == "ctrl+," && !m.optionsOpen && !m.themesOpen && !m.commandsOpen && m.longReader == nil {
			m.openOptionsBrowser(); return m, nil
		}
		if m.optionsOpen && m.longReader == nil && keyMsg.Keystroke() != "ctrl+c" && keyMsg.Keystroke() != "ctrl+q" {
			if m.optionsEditField!=""{
				switch keyMsg.Keystroke(){
				case "enter":m.finishOptionsEdit()
				case "esc","escape":m.cancelOptionsEdit()
				default:var cmd tea.Cmd;m.input,cmd=m.input.Update(msg);return m,cmd
				}
				return m,nil
			}
			oldMode:=normalizeColorMode(m.cfg.ColorMode)
			m.optionsKey(keyMsg.Keystroke())
			if oldMode!=normalizeColorMode(m.cfg.ColorMode){return m,m.colorProfileCommand()}
			return m,nil
		}
		if m.commandsOpen {
			switch keyMsg.Keystroke() {
			case "esc","escape": m.closeCommandsBrowser(); return m,nil
			case "pgup": m.commandsScroll-=m.commandsVisibleHeight()
			case "pgdown": m.commandsScroll+=m.commandsVisibleHeight()
			case "ctrl+home": m.commandsScroll=0
			case "ctrl+end": m.commandsScroll=m.maxCommandsScroll()
			case "left":
				if m.input.Value()=="" { m.selectCommandsTab(m.commandsTab-1); return m,nil }
			case "right":
				if m.input.Value()=="" { m.selectCommandsTab(m.commandsTab+1); return m,nil }
			}
			switch keyMsg.Keystroke() {
			case "pgup","pgdown","ctrl+home","ctrl+end":
				m.clampCommandsScroll(); return m,nil
			}
		}
		if m.longReader != nil {
			// Reader navigation takes only dedicated keys. Normal typing,
			// editing, Enter and quit shortcuts go through the shared
			// composer logic, just as in the other panels.
			switch keyMsg.Keystroke() {
			case "esc", "escape":
				m.closeLongReader()
				return m, nil
			case "pgup":
				m.longReaderScroll -= m.longReaderVisibleHeight()
			case "pgdown":
				m.longReaderScroll += m.longReaderVisibleHeight()
			case "ctrl+home":
				m.longReaderScroll = 0
			case "ctrl+end":
				m.longReaderScroll = m.maxLongReaderScroll()
			default:
				// Arrow keys still edit or navigate the composer normally.
				break
			}
			switch keyMsg.Keystroke() {
			case "pgup", "pgdown", "ctrl+home", "ctrl+end":
				m.clampLongReaderScroll()
				return m, nil
			}
		}
		if m.themesOpen {
			if m.themeIncoming != nil {
				switch keyMsg.Keystroke() {
				case "esc", "escape":
					m.closeReceivedTheme()
					return m,nil
				case "up", "pgup":
					m.scrollThemeDetails(-3)
					return m,nil
				case "down", "pgdown":
					m.scrollThemeDetails(3)
					return m,nil
				case "ctrl+home":
					m.themeDetailsScroll = 0
					return m,nil
				case "ctrl+end":
					m.themeDetailsScroll = m.maxThemeDetailsScroll()
					return m,nil
				case "ctrl+c", "ctrl+q":
					m.sendTyping(false)
					m.quitting = true
					return m,tea.Quit
				}
				return m,nil
			}
			if m.themeShareConfirm {
				switch keyMsg.Keystroke() {
				case "esc", "escape":
					m.themeShareConfirm = false
					m.themeEditError = ""
					return m,nil
				case "enter":
					m.confirmThemeShare()
					return m,nil
				case "ctrl+c", "ctrl+q":
					m.sendTyping(false)
					m.quitting = true
					return m,tea.Quit
				}
				return m,nil
			}
			if m.themePacking {
				if m.themePackNaming {
					switch keyMsg.Keystroke() {
					case "enter":
						m.finishThemePacking()
						return m, nil
					case "esc", "escape":
						m.cancelThemePackNaming()
						return m, nil
					}
				} else {
					switch keyMsg.Keystroke() {
					case "esc", "escape":
						m.cancelThemePacking()
						return m, nil
					case "enter":
						m.beginThemePackNaming()
						return m, nil
					case "space":
						m.toggleThemePacking(m.themeSelected)
						return m, nil
					case "up":
						m.moveThemeSelection(-1)
						return m, nil
					case "down":
						m.moveThemeSelection(1)
						return m, nil
					case "pgup":
						m.moveThemeSelection(-m.themeVisibleRows())
						return m, nil
					case "pgdown":
						m.moveThemeSelection(m.themeVisibleRows())
						return m, nil
					case "home":
						m.selectThemeEntry(0)
						return m, nil
					case "end":
						m.selectThemeEntry(len(m.themeEntries)-1)
						return m, nil
					}
					if keyMsg.Text == " " {
						m.toggleThemePacking(m.themeSelected)
						return m, nil
					}
				}
				// Pack naming uses the composer, but never lets normal
				// theme shortcuts apply or save a different theme.
				if keyMsg.Keystroke() == "ctrl+c" || keyMsg.Keystroke() == "ctrl+q" {
					m.sendTyping(false)
					m.quitting = true
					return m, tea.Quit
				}
				if !m.themePackNaming {
					return m, nil
				}
			} else if m.themeEditField == "" && isThemeApplyShortcut(keyMsg) {
				m.applySelectedTheme()
				return m, nil
			}
			if !m.themePacking && isThemeSaveShortcut(keyMsg) {
				if m.themeEditField == "" {
					m.saveSelectedThemeEdits()
				}
				return m, nil
			}
			if !m.themePacking {
				switch keyMsg.Keystroke() {
				case "enter":
					if m.themeEditField != "" {
						m.finishThemeFieldEdit()
						return m, nil
					}
				case "esc", "escape":
					if m.themeEditField != "" {
						m.cancelThemeFieldEdit()
						return m, nil
					}
					if !m.confirmThemeDiscard() {
						return m, nil
					}
					m.themesOpen = false
					if m.splashOpen {
						m.cycleSplashLogo()
					}
					m.themeError = ""
					m.themeEditError = ""
					return m, nil
				case "ctrl+s":
					if m.themeEditField == "" {
						m.saveSelectedThemeEdits()
					}
					return m, nil
				case "up":
					if m.themeEditField == "" && m.input.Value() == "" {
						m.moveThemeSelection(-1)
						return m, nil
					}
				case "down":
					if m.themeEditField == "" && m.input.Value() == "" {
						m.moveThemeSelection(1)
						return m, nil
					}
				case "pgup":
					if m.themeEditField == "" && m.input.Value() == "" {
						m.moveThemeSelection(-m.themeVisibleRows())
						return m, nil
					}
				case "pgdown":
					if m.themeEditField == "" && m.input.Value() == "" {
						m.moveThemeSelection(m.themeVisibleRows())
						return m, nil
					}
				case "home":
					if m.themeEditField == "" && m.input.Value() == "" {
						m.selectThemeEntry(0)
						return m, nil
					}
				case "end":
					if m.themeEditField == "" && m.input.Value() == "" {
						m.selectThemeEntry(len(m.themeEntries) - 1)
						return m, nil
					}
				case "f2":
					if m.themeEditField == "" {
						m.applySelectedTheme()
					}
					return m, nil
				case "ctrl+c", "ctrl+q":
					m.sendTyping(false)
					m.quitting = true
					return m, tea.Quit
				default:
					// Ordinary text and composer editing keys continue to the
					// textarea. Enter confirms a field edit and otherwise sends.
				}
			}
		}
		if keyMsg.Keystroke() == "tab" && m.themeEditField == "" && !m.themePackNaming &&
			!m.themeShareConfirm && m.themeIncoming == nil && m.longReader == nil {
			if m.completeMentionTab() {
				if m.connected {
					m.syncTypingState()
					return m, tea.Batch(m.startCursorBlink(), m.scheduleTypingClear())
				}
				return m, m.startCursorBlink()
			}
		}
		switch composerKeystroke(keyMsg) {

		case "esc", "escape":
			if m.splashOpen {
				m.splashOpen = false
				m.splashScrollDragging = false
				m.splashScrollbarHoldDirection = 0
				m.splashScrollbarHoldGeneration++
				return m, nil
			}
			if m.usersOpen {
				m.usersOpen = false
				m.usersScrollDragging = false
				m.usersScrollbarHoldDirection = 0
				m.usersScrollbarHoldGeneration++
				return m, nil
			}

		case "ctrl+o":
			if m.usersOpen {
				m.usersOpen = false
				m.usersScrollDragging = false
				m.usersScrollbarHoldDirection = 0
				m.usersScrollbarHoldGeneration++
				return m, nil
			}

		case "ctrl+c", "ctrl+q":
			m.sendTyping(false)
			m.quitting = true
			// main closes the socket after Program.Run returns; avoid racing the
			// packet reader and rendering a transient Disconnected state.
			return m, tea.Quit

		case "pgup":
			m.scrollPage(true)
			return m, nil

		case "pgdown":
			m.scrollPage(false)
			return m, nil

		case "ctrl+home":
			if m.splashOpen {
				m.splashScroll = 0
				return m, nil
			}
			m.scroll = m.maxScroll()
			m.refreshRenderedWindow()
			m.refreshMessageHover()
			return m, nil

		case "ctrl+end":
			if m.splashOpen {
				m.splashScroll = m.maxSplashScroll()
				return m, nil
			}
			m.scroll = 0
			m.clampScroll()
			return m, nil

		case "backspace":
			if m.replyTargetID != "" && !m.input.HasSelection() && m.input.Line() == 0 && m.input.Column() == 0 {
				m.cancelReply()
				return m, nil
			}

		case "shift+enter", "ctrl+n", "ctrl+j":
			if composerKeystroke(keyMsg)=="shift+enter" && m.longSendUsesShiftEnter(){
				m.sendCurrentMessage()
				if m.fxSalt==0 {m.fxSalt=uint64(time.Now().UnixNano())}
				return m,m.ensureChatFXTick()
			}
			m.input.InsertString("\n")
			handledNewline = true

		case "enter":
			if m.longSendUsesShiftEnter(){
				m.input.InsertString("\n")
				handledNewline=true
			}else{
				m.sendCurrentMessage()
				if m.fxSalt == 0 { m.fxSalt = uint64(time.Now().UnixNano()) }
				return m, m.ensureChatFXTick()
			}
		}
	}

	// -------------------------------------------------------------------------
	// Pass the keyboard event to the textarea.
	//
	// THIS IS IMPORTANT.
	//
	// The textarea must receive the key event or the character won't
	// actually appear in the input box.
	// -------------------------------------------------------------------------

	var inputCmd tea.Cmd

	if !handledNewline {
		m.input, inputCmd = m.input.Update(msg)
	}
	// Raise the composer cap only while writing a /long message.
	if m.longComposerDraft() {
		m.input.CharLimit = maxLongMessage + len("/long ")
	} else {
		m.input.CharLimit = maxMessage
	}
	if keyMsg, ok := msg.(tea.KeyPressMsg); ok && m.replyTargetID != "" && m.input.Value() == "" {
		if keyMsg.String() == "backspace" || keyMsg.String() == "delete" {
			m.cancelReply()
		}
	}
	if m.input.DynamicHeight!=m.adaptiveComposerActive(){m.resizeInput()}
	if m.input.Height() != previousInputHeight {
		// Scroll limits depend on the available pane height, so recompute them
		// only when the adaptive textarea actually changes height.
		m.clampScroll()
		m.clampUsersScroll()
		m.clampSplashScroll()
	}

	// -------------------------------------------------------------------------
	// Typing detection
	// -------------------------------------------------------------------------

	if keyMsg, ok := msg.(tea.KeyPressMsg); ok {
		if m.connected && (handledNewline || isTextInputKey(keyMsg)) && m.themeEditField == "" && !m.themePackNaming {

			// Start blinking only when there is actual text.
			blinkCmd := m.startCursorBlink()

			m.syncTypingState()

			// Consider the user to have stopped typing after
			// 1.2 seconds without another editing key.
			typingCmd := m.scheduleTypingClear()

			return m, tea.Batch(
				inputCmd,
				blinkCmd,
				typingCmd,
			)
		}
	}

	// If the textarea is empty, make sure the cursor isn't blinking.
	if m.input.Value() == "" {
		m.stopCursorBlink()
	}

	return m, inputCmd
}

const mouseMotionFrameInterval = time.Second / 60

// applyMouseMotion processes the latest pointer position. The motion filter
// calls this at most once per frame, regardless of how many terminal motion
// events arrived during that interval.
func (m *model) applyMouseMotion(x, y int) {
	m.lastMouseX = x
	m.lastMouseY = y
	m.mousePositionKnown = true

	if m.optionsOpen && m.optionsDividerDragging{m.setOptionsDivider(x);return}
	if m.optionsOpen && m.optionsRailDragging!=0{m.dragOptionsRail(y);return}
	if m.optionsOpen && m.optionsCategoryDragging{m.setOptionsCategoryThumb(y-m.optionsFirstY()-m.optionsCategoryDragOffset);return}
	if m.themesOpen && m.themeDividerDragging {
		m.setThemeBrowserDivider(x)
		return
	}
	if m.themesOpen && m.themeListScrollDragging {
		_,thumbHeight,trackHeight := m.themeScrollbarGeometry(themeListPane)
		top := y - 5 - m.themeListScrollDragOffset
		m.setThemeScrollFromThumbTop(themeListPane,min(max(0,top),max(0,trackHeight-thumbHeight)))
		return
	}
	if m.themesOpen && m.themeDetailsScrollDragging {
		_,thumbHeight,trackHeight := m.themeScrollbarGeometry(themeDetailsPane)
		top := y - 3 - m.themeDetailsScrollDragOffset
		m.setThemeScrollFromThumbTop(themeDetailsPane,min(max(0,top),max(0,trackHeight-thumbHeight)))
		return
	}
	if m.inputSelecting {
		localX, localY := m.inputSelectionCoordinates(x, y)
		m.input.ExtendSelection(localX, localY)
		m.refreshMessageHover()
		return
	}
	if m.commandsOpen && m.commandsDragging {
		_,thumb,track:=m.commandsScrollbarThumb()
		m.setCommandsScrollFromThumbTop(min(max(0,y-3-m.commandsDragOffset),max(0,track-thumb)))
		return
	}
	if m.splashOpen && m.splashScrollDragging {
		_, thumbHeight, trackHeight := m.splashScrollbarThumb()
		target := y - 3 - m.splashScrollDragOffset
		target = min(max(target, 0), max(0, trackHeight-thumbHeight))
		m.setSplashScrollFromThumbTop(target)
		return
	}
	if m.usersOpen && m.usersScrollDragging {
		_, thumbHeight, trackHeight := m.usersScrollbarThumb()
		target := y - 3 - m.usersScrollDragOffset
		target = min(max(target, 0), max(0, trackHeight-thumbHeight))
		m.setUsersScrollFromThumbTop(target)
		return
	}
	if m.longReader != nil && m.longReaderDragging {
		_, thumbHeight, trackHeight := m.longReaderScrollbarThumb()
		trackY := y-3-m.longReaderDragOffset
		m.setLongReaderScrollFromThumbTop(min(max(0,trackY),max(0,trackHeight-thumbHeight)))
		return
	}
	if m.scrollDragging && !m.usersOpen && !m.splashOpen {
		target := y - 3 - m.scrollDragOffset
		m.setScrollFromThumbTopForLineCount(target, len(m.renderMessageLines()))
		return
	}
	m.refreshMessageHover()
}

// scrollPage applies the same viewport movement for keyboard and footer clicks.
func (m *model) scrollPage(up bool) {
	if m.optionsOpen && m.longReader == nil {
		step := m.optionsVisibleRows()
		if m.optionsHelpTitle!=""{step=m.optionsHelpVisibleRows()}
		if up { m.scrollOptions(-step) } else { m.scrollOptions(step) }; return
	}
	if m.commandsOpen {
		if up {m.commandsScroll-=m.commandsVisibleHeight()} else {m.commandsScroll+=m.commandsVisibleHeight()}
		m.clampCommandsScroll(); return
	}
	if m.longReader != nil {
		if up {
			m.longReaderScroll -= m.longReaderVisibleHeight()
		} else {
			m.longReaderScroll += m.longReaderVisibleHeight()
		}
		m.clampLongReaderScroll()
		return
	}

	if m.themesOpen {
		step := m.themeVisibleRows()
		if up { m.moveThemeSelection(-step) } else { m.moveThemeSelection(step) }
		return
	}
	if m.splashOpen {
		step := max(1, m.splashPanelHeight()/2)
		if up {
			m.splashScroll -= step
		} else {
			m.splashScroll += step
		}
		m.clampSplashScroll()
		return
	}
	if m.usersOpen {
		step := max(1, m.usersPanelHeight())
		if up {
			m.usersScroll -= step
		} else {
			m.usersScroll += step
		}
		m.clampUsersScroll()
		return
	}
	if up {
		m.scroll += m.messageHeight() / 2
	} else {
		m.scroll -= m.messageHeight() / 2
	}
	m.clampScroll()
}

func isTextInputKey(
	msg tea.KeyPressMsg,
) bool {
	// Printable characters.
	if len(msg.Text) > 0 {
		for _, r := range msg.Text {
			if r >= 32 {
				return true
			}
		}
	}

	// Editing keys.
	switch msg.String() {
	case "backspace", "delete", "shift+enter", "ctrl+n", "ctrl+j":
		return true
	}

	return false
}

const typingClearDelay = 1200 * time.Millisecond

// scheduleTypingClear keeps only one outstanding timer for a continuous
// typing burst. Later keystrokes move the deadline; the first timer wakes once
// and, if necessary, arms a single replacement for the remaining quiet time.
func (m *model) scheduleTypingClear() tea.Cmd {
	m.typingGeneration++
	m.lastTypingAt = time.Now()
	if m.typingTimerPending {
		return nil
	}
	m.typingTimerPending = true
	generation := m.typingGeneration
	return tea.Tick(typingClearDelay, func(time.Time) tea.Msg {
		return typingClearMsg{generation: generation}
	})
}

// draftWhisperTarget distinguishes a whisper draft from an ordinary chat
// message. Resolve a full username only: a partial @d must never notify @don.
// Existing whisper reply targets share the same private typing mechanism.
func (m model) draftWhisperTarget() (private bool, target string) {
	if m.replyTargetID != "" {
		if parent, ok := m.messageByID[m.replyTargetID]; ok && parent.Type == "whisper_result" {
			name := parent.User.Name
			if strings.EqualFold(name, m.user.Name) {
				name = parent.WhisperTo
			}
			if name != "" {
				return true, "@" + name
			}
			return true, ""
		}
	}
	fields := strings.Fields(m.input.Value())
	if len(fields) == 0 || !strings.EqualFold(fields[0], "/whisper") {
		return false, ""
	}
	if len(fields) < 2 || !strings.HasPrefix(fields[1], "@") {
		return true, ""
	}
	for _, user := range m.onlineUsers {
		if strings.EqualFold(user.Name, fields[1][1:]) {
			return true, "@" + user.Name
		}
	}
	return true, ""
}

func (m *model) syncTypingState() {
	private, target := m.draftWhisperTarget()
	if strings.TrimSpace(m.input.Value()) == "" {
		target = ""
		private = true
	}
	if m.isTyping && ((!private && m.typingWhisperTarget != "") ||
		(private && (target == "" || m.typingWhisperTarget != target))) {
		m.sendTyping(false)
		m.isTyping = false
		m.typingWhisperTarget = ""
	}
	if !m.isTyping && (!private || target != "") {
		m.typingWhisperTarget = target
		m.isTyping = true
		m.sendTyping(true)
	}
}

func (m model) sendTyping(typing bool) {
	packet := Packet{Type: "typing", Room: m.room, Typing: typing}
	if m.typingWhisperTarget != "" {
		packet.Type = "whisper_typing"
		packet.WhisperTo = m.typingWhisperTarget
	}
	_ = m.client.send(packet)
}

 // Enter is a physical key, not printable text. Some terminal keyboard
 // protocols also attach CR/LF text to a modified Enter event.
func composerKeystroke(key tea.KeyPressMsg) string {
	if key.Code==tea.KeyEnter || key.Code==tea.KeyKpEnter {
		// Ignore lock-state bits, but do not turn Ctrl/Alt combinations into sends.
		if key.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModMeta|tea.ModSuper|tea.ModHyper)==0{
			if key.Mod&tea.ModShift!=0{return "shift+enter"}
			return "enter"
		}
	}
	return key.Keystroke()
}

type longSendConfirmTimeout struct{generation int}
type unreadFlashTick struct{generation int}
func unreadFlashCmd(g int)tea.Cmd{return tea.Tick(180*time.Millisecond,func(time.Time)tea.Msg{return unreadFlashTick{g}})}
func (m *model) markUnreadBelow()tea.Cmd{
	m.unreadBelow=true;m.unreadFlashPhase=0;m.unreadFlashGeneration++
	return unreadFlashCmd(m.unreadFlashGeneration)
}
