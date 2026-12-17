package main

import (
	"time"
)

const (
	socketPath = "/tmp/zealot.sock"
	maxMessage = 4000
)

// -----------------------------------------------------------------------------
// Wire protocol
// -----------------------------------------------------------------------------

type User struct {
	Name   string `json:"name"`
	Color  string `json:"color"`
	Typing bool   `json:"typing,omitempty"`
	Away   bool   `json:"away,omitempty"`
}

// RoomInfo is an authoritative directory snapshot. Users is included only in
// a room_info response, not in every directory row. ID identifies this room
// instance, even if a room with the same name is later recreated.
type RoomInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Online         int    `json:"online"`
	Away           int    `json:"away"`
	HistoryEnabled bool   `json:"history_enabled"`
	Users          []User `json:"users,omitempty"`
	Settings RoomSettings `json:"settings"`
	IdleDeadline *time.Time `json:"idle_deadline,omitempty"`
}

// RoomSettings are daemon-controlled and do not change the history policy.
type RoomSettings struct {
 Persistent bool `json:"persistent,omitempty"`
 AutoCloseSeconds int `json:"auto_close_seconds,omitempty"`
 AnyoneCanClose bool `json:"anyone_can_close,omitempty"`
}

// PollData is a per-viewer snapshot. Vote totals are withheld until that
// viewer has voted or the poll has closed. Choice is one-based (zero = none).
type PollData struct {
	ID string `json:"id"`
	Version int `json:"version"`
	Question string `json:"question"`
	Options []string `json:"options"`
	Counts []int `json:"counts,omitempty"`
	Total int `json:"total"`
	Choice int `json:"choice,omitempty"`
	Choices []int `json:"choices,omitempty"`
	Multi bool `json:"multi,omitempty"`
	Closed bool `json:"closed,omitempty"`
	ResultsVisible bool `json:"results_visible,omitempty"`
}

type Packet struct {
	Type       string    `json:"type"`
	RoomBrowser bool     `json:"room_browser,omitempty"`
	RoomLifecycle bool `json:"room_lifecycle,omitempty"`
	RoomSettings *RoomSettings `json:"room_settings,omitempty"`
	RoomOwnerToken string `json:"room_owner_token,omitempty"`
	RoomAction string    `json:"room_action,omitempty"`
	RoomID     string    `json:"room_id,omitempty"`
	Rooms      []RoomInfo `json:"rooms,omitempty"`
	RoomInfo   *RoomInfo `json:"room_info,omitempty"`
	Away       bool      `json:"away,omitempty"`
	ID         string    `json:"id,omitempty"`
	ReplyTo    string    `json:"reply_to,omitempty"`
	Room       string    `json:"room,omitempty"`
	User       User      `json:"user,omitempty"`
	Text       string    `json:"text,omitempty"`
	FX string `json:"fx,omitempty"`
	FXLaunchNotice bool `json:"fx_launch_notice,omitempty"`
	FXSeconds int `json:"fx_seconds,omitempty"`
	FXUntil time.Time `json:"fx_until,omitempty"`
	ColorBefore string `json:"color_before,omitempty"`
	ColorAfter  string `json:"color_after,omitempty"`
	FortuneTo  string    `json:"fortune_to,omitempty"`
	WhisperTo  string    `json:"whisper_to,omitempty"`
	Poll       *PollData `json:"poll,omitempty"`
	Theme      *ThemePreset `json:"theme,omitempty"`
	Mentions   []string  `json:"mentions,omitempty"`
	Time       time.Time `json:"time,omitempty"`
	Typing     bool      `json:"typing,omitempty"`
	AddHistory bool      `json:"add_history,omitempty"`
	Ephemeral   bool      `json:"ephemeral,omitempty"`
	Rainbow     bool      `json:"rainbow,omitempty"`
	RainbowPhase float64   `json:"rainbow_phase,omitempty"`
	XKeyscore    int       `json:"xkeyscore,omitempty"`
	Long         bool      `json:"long,omitempty"`
	Spoiler      bool      `json:"spoiler,omitempty"`
	Users       []User    `json:"users,omitempty"`
}
