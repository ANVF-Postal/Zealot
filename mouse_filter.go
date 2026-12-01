package main

import (
	"sync"
	"fmt"
	"io"
	"time"

	tea "charm.land/bubbletea/v2"
)

// mouseMotionState stores the newest terminal pointer coordinate and whether
// a frame refresh is already queued. The state is shared by the input filter
// and the model update loop, so all access is protected by this mutex.
type mouseMotionState struct {
	mu      sync.Mutex
	x       int
	y       int
	known   bool
	pending bool
}

func (s *mouseMotionState) record(x, y int) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.x = x
	s.y = y
	s.known = true
	s.mu.Unlock()
}

// capture stores every incoming pointer position, but only admits the first
// event in a frame. Intermediate motion can be discarded because the latest
// coordinate fully describes the pointer state needed by hover and dragging.
func (s *mouseMotionState) capture(x, y int) bool {
	if s == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.x = x
	s.y = y
	s.known = true
	if s.pending {
		return false
	}
	s.pending = true
	return true
}

// position returns the latest pointer coordinate without releasing the
// pending frame slot. Mouse release uses this to apply the final drag position
// before it ends the drag, while leaving the scheduled frame intact.
func (s *mouseMotionState) position() (x, y int, known bool) {
	if s == nil {
		return 0, 0, false
	}
	s.mu.Lock()
	x, y, known = s.x, s.y, s.known
	s.mu.Unlock()
	return
}

// takeAndRelease returns the newest position and opens the slot for the next
// frame. It is called only when the one scheduled frame message is handled.
func (s *mouseMotionState) takeAndRelease() (x, y int, known bool) {
	if s == nil {
		return 0, 0, false
	}
	s.mu.Lock()
	x, y, known = s.x, s.y, s.known
	s.pending = false
	s.mu.Unlock()
	return
}

type mouseMotionFilter struct {
	state *mouseMotionState
	wheelLog io.Writer
}

// filter bounds pointer-driven work to one update per frame, including active
// scrollbar drags and text selection. Clicks, releases, key events and all
// non-motion messages are always passed through immediately.
func (f mouseMotionFilter) filter(current tea.Model, msg tea.Msg) tea.Msg {
	if wheel, ok := msg.(tea.MouseWheelMsg); ok && f.wheelLog != nil {
		if m, ok := current.(model); ok {
			panel := "chat"
			offset := m.scroll
			switch {
			case m.optionsOpen && m.longReader == nil:
				panel, offset = "settings", m.optionsScroll
				if m.optionsHelpTitle != "" {panel, offset = "settings-help", m.optionsHelpScroll}
			case m.commandsOpen: panel, offset = "commands", m.commandsScroll
			case m.longReader != nil: panel, offset = "reader", m.longReaderScroll
			case m.themesOpen:
				panel, offset = "themes-list", m.themeSelected
				if wheel.X > m.themeBrowserDividerX() {panel, offset = "themes-details", m.themeDetailsScroll}
			case m.splashOpen: panel, offset = "splash", m.splashScroll
			case m.usersOpen: panel, offset = "users", m.usersScroll
			}
			fmt.Fprintf(f.wheelLog, "%s button=%v x=%d y=%d panel=%s step=%d before=%d\n", time.Now().Format("15:04:05.000000"), wheel.Button, wheel.X, wheel.Y, panel, m.cfg.scrollLines(), offset)
		}
	}
	motion, ok := msg.(tea.MouseMotionMsg)
	if !ok || f.state == nil {
		return msg
	}
	if !f.state.capture(motion.X, motion.Y) {
		return nil
	}
	return msg
}
