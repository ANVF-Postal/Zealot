package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// -----------------------------------------------------------------------------
// Configuration
// -----------------------------------------------------------------------------

// Theme contains the colors used by Zealot's ordinary interface. Special
// effects such as rainbow rendering and XKeyscore artwork intentionally keep
// their own palettes.
type Theme struct {
	Background               string `toml:"background"`
	TextColor                string `toml:"text_color"`
	BorderColor              string `toml:"border_color"`
	AccentColor              string `toml:"accent_color"`
	HoverTextColor           string `toml:"hover_text_color"`
	MutedTextColor           string `toml:"muted_text_color"`
	MentionBackgroundColor   string `toml:"mention_background_color"`
	SelectionBackgroundColor string `toml:"selection_background_color"`
}

type Config struct {
	ColorMode string
	HideScrollbars bool
	KeepFXRunningInMenus bool
	HideKeyboardShortcuts bool
	DisableCursorBlink bool
	ConfirmLongSend bool
	DisableHoverHighlight bool
	SuppressRainbow bool
	Name             string
	UserColor        string
	Bell             bool
	BellMention bool
	HideTimestamps bool
	TwelveHourTime bool
	TimeOffsetMinutes int
	DisableMentionHighlight bool
	MonochromeNames bool
	QuitWithoutConfirm bool
	ShowStartupSplash bool
	FixedSplashLogo bool
	ZealotLogo int
	LinesPerScroll int
	CompactMode string
	HideCompactTimestamps bool
	DisableMouse bool
	FXDisabled bool
	FXSuppressLaunchMessages bool
	FXFPS int
	FXBlocked uint16
	InputHeight      int
	AdaptiveHeight   bool
	AdaptOnlyLong bool
	LongShiftEnterSend bool
	HeightMaxPercent int
	Theme
}

func defaultTheme() Theme {
	return Theme{
		Background:             "#111318",
		TextColor:              "#E6E6E6",
		BorderColor:            "#444B5A",
		AccentColor:            "#7C5CFC",
		HoverTextColor:         "#F9F871",
		MutedTextColor:         "#707786",
		MentionBackgroundColor:   "#3C3622",
		SelectionBackgroundColor: "#3D5275",
	}
}

func defaultConfig() Config {
	return Config{
		Name:             "Anonymous",
		Bell:             true,
		FXFPS: chatFXDefaultFPS,
		LinesPerScroll: 3,
		InputHeight:      1,
		AdaptiveHeight:   false,
		HeightMaxPercent: 30,
		UserColor:        "#7CFFCB",
		Theme:            defaultTheme(),
	}
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}

	return filepath.Join(dir, "zealot", "config.toml")
}

func loadConfig() (Config, error) {
	cfg := defaultConfig()
	path := configPath()

	data, err := os.ReadFile(path)

	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return cfg, err
		}

		if err := os.WriteFile(
			path,
			[]byte(defaultConfigFile()),
			0600,
		); err != nil {
			return cfg, err
		}

		if err := ensureThemeLibrary(); err != nil {
			return cfg, err
		}
		return cfg, nil
	}

	if err != nil {
		return cfg, err
	}

	cfg=parseConfigData(data)
	if err := ensureThemeColorsInConfig(path, data, cfg.Theme); err != nil {return cfg,err}
	if err := ensureThemeLibrary(); err != nil {return cfg,err}
	return cfg,nil
}

// parseConfigData shares startup parsing with the read-only reload action.
func parseConfigData(data []byte) Config {
	cfg:=defaultConfig()
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if comment := tomlCommentOffset(line); comment >= 0 {
			line = strings.TrimSpace(line[:comment])
		}

		if line == "" {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		value = strings.Trim(value, `"`)

		switch key {
		case "suppress_rainbow_colors":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.SuppressRainbow=v}
		case "highlight_hovered_messages":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.DisableHoverHighlight=!v}
		case "confirm_long_send":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.ConfirmLongSend=v}
		case "cursor_blinking":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.DisableCursorBlink=!v}
		case "show_keyboard_shortcuts":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.HideKeyboardShortcuts=!v}
		case "pause_fx_in_menus":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.KeepFXRunningInMenus=!v}
		case "show_scrollbars":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.HideScrollbars=!v}
		case "color_mode":
			cfg.ColorMode=normalizeColorMode(value)
		case "name":
			cfg.Name = value
		case "user_color":
			cfg.UserColor = value
		case "background":
			cfg.Theme.Background = value
		case "text_color":
			cfg.Theme.TextColor = value
		case "border_color":
			cfg.Theme.BorderColor = value
		case "accent_color":
			cfg.Theme.AccentColor = value
		case "hover_text_color":
			cfg.Theme.HoverTextColor = value
		case "muted_text_color":
			cfg.Theme.MutedTextColor = value
		case "mention_background_color":
			cfg.Theme.MentionBackgroundColor = value
		case "selection_background_color":
			cfg.Theme.SelectionBackgroundColor = value
		case "bell":
			if strings.EqualFold(value,"mention") {cfg.Bell=true;cfg.BellMention=true
			} else if enabled,err:=strconv.ParseBool(value);err==nil {cfg.Bell=enabled;cfg.BellMention=false}
		case "show_timestamps":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.HideTimestamps=!v}
		case "timestamp_12_hour":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.TwelveHourTime=v}
		case "timestamp_offset_minutes":
			if v,err:=strconv.Atoi(value);err==nil{cfg.TimeOffsetMinutes=min(1439,max(-1439,v))}
		case "monochrome_names":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.MonochromeNames=v}
		case "adapt_only_long":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.AdaptOnlyLong=v}
		case "long_shift_enter_send":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.LongShiftEnterSend=v}
		case "highlight_mentions":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.DisableMentionHighlight=!v}
		case "confirm_quit":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.QuitWithoutConfirm=!v}
		case "compact_hide_timestamps":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.HideCompactTimestamps=v}
		case "mouse_support":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.DisableMouse=!v}
		case "compact_mode":
			switch strings.ToLower(value){case "on","off","resize":cfg.CompactMode=strings.ToLower(value)}
		case "lines_per_scroll":
			if v, err := strconv.Atoi(value); err == nil { cfg.LinesPerScroll = min(99,max(1,v)) }
		case "show_startup_splash":
			if v,err:=strconv.ParseBool(value);err==nil {cfg.ShowStartupSplash=v}
		case "Zealot_logo", "zealot_logo":
			if v,err:=strconv.Atoi(value);err==nil{cfg.ZealotLogo=min(max(0,v),len(splashLogos)-1)}
		case "random_splash_logo":
			if v,err:=strconv.ParseBool(value);err==nil {cfg.FixedSplashLogo=!v}
		case "chatfx_suppress_launch_messages":
			if v,err:=strconv.ParseBool(value);err==nil{cfg.FXSuppressLaunchMessages=v}
		case "chatfx_enabled":
			if v,err:=strconv.ParseBool(value);err==nil {cfg.FXDisabled=!v}
		case "chatfx_fps":
			if v,err:=strconv.Atoi(value);err==nil && v>=1 && v<=chatFXMaxFPS {cfg.FXFPS=v}
		case "chatfx_blocked":
			cfg.FXBlocked=0
			for _,name:=range strings.Split(value,","){cfg.FXBlocked|=optionsEffectBit(strings.TrimSpace(name))}
		case "input_height":
			if height, err := strconv.Atoi(value); err == nil {
				cfg.InputHeight = height
			}
		case "adaptive_height", "adaptive_input": // Keep accepting the earlier key as an alias.
			if enabled, err := strconv.ParseBool(value); err == nil {
				cfg.AdaptiveHeight = enabled
			}
		case "height_max_percent", "input_max_percent": // Keep accepting the earlier key as an alias.
			if percent, err := strconv.Atoi(value); err == nil {
				cfg.HeightMaxPercent = percent
			}
		}
	}

	if cfg.InputHeight < 1 {
		cfg.InputHeight = 1
	}
	if cfg.InputHeight > 8 {
		cfg.InputHeight = 8
	}
	if cfg.HeightMaxPercent < 1 {
		cfg.HeightMaxPercent = 1
	}
	if cfg.HeightMaxPercent > 100 {
		cfg.HeightMaxPercent = 100
	}

	if strings.TrimSpace(cfg.Name) == "" {
		cfg.Name = "Anonymous"
	}

	return cfg
}

func defaultConfigFile() string {
	// Generate values from the same defaults and serializer used when saving.
	// Comment headings are intentionally not TOML tables: existing flat keys
	// remain compatible with older clients and hand-edited configurations.
	values := make(map[string]string)
	for _, entry := range configFileValues(defaultConfig()) {
		values[entry.key] = entry.value
	}
	var out strings.Builder
	out.WriteString("# Zealot configuration\n#\n# Colors may be ANSI colors (\"12\"), 256-color numbers,\n# or hexadecimal colors (\"#7CFFCB\").\n")
	writeSection := func(name string) {
		fmt.Fprintf(&out, "\n#================\n# %s\n#================\n\n", name)
	}
	writeSetting := func(key, comment string) {
		if comment != "" {fmt.Fprintf(&out,"# %s\n",comment)}
		fmt.Fprintf(&out,"%s = %s\n",key,values[key])
	}
	writeSection("GENERAL")
	writeSetting("name", "Your display name.")
	writeSetting("user_color", "Your username color.")
	out.WriteByte('\n')
	writeSetting("show_startup_splash", "Open the splash screen at startup.")
	writeSetting("random_splash_logo", "Rotate the splash logo instead of keeping a fixed one.")
	writeSetting("Zealot_logo", fmt.Sprintf("Saved splash logo index: 0-%d (%d available logos; used when random_splash_logo is false).", max(0,len(splashLogos)-1),len(splashLogos)))
	out.WriteByte('\n')
	writeSetting("lines_per_scroll", "Number of rows moved per mousewheel event (1-99).")
	out.WriteByte('\n')
	writeSetting("show_keyboard_shortcuts", "Control the footer containing keyboard hints and clickable controls.")
	writeSetting("show_scrollbars", "Show scrollbars in chat and menus; wheel and keyboard scrolling remain available.")
	out.WriteByte('\n')
	writeSetting("compact_mode", "Compact chat layout: on, off, or resize (automatic at 48 columns).")
	writeSetting("compact_hide_timestamps", "Hide timestamps only while compact chat mode is active.")
	writeSection("CHAT")
	writeSetting("bell", "Notification bell: true, false, or \"mention\".")
	out.WriteByte('\n')
	writeSetting("show_timestamps", "Show message timestamps in chat.")
	writeSetting("timestamp_12_hour", "Use a 12-hour clock instead of a 24-hour clock.")
	writeSetting("timestamp_offset_minutes", "Signed adjustment to local time in minutes (-1439 to 1439).")
	out.WriteByte('\n')
	writeSetting("highlight_mentions", "Highlight the background of messages mentioning you.")
	writeSetting("highlight_hovered_messages", "Control pointer-driven message highlighting.")
	out.WriteByte('\n')
	writeSetting("suppress_rainbow_colors", "Display rainbow messages in normal text colors.")
	writeSetting("monochrome_names", "Display usernames in the local theme accent rather than their individual colors.")
	out.WriteByte('\n')
	writeSetting("confirm_quit", "Require confirmation when clicking Quit.")
	writeSection("COMPOSER")
	writeSetting("input_height", "Minimum visible text rows in the composer (1-8).")
	writeSetting("adaptive_height", "Grow the composer as you type (true/false).")
	writeSetting("height_max_percent", "Maximum share of terminal height used by the composer (1-100).")
	writeSetting("adapt_only_long", "Restrict adaptive composer height to /long drafts (requires adaptive_height).")
	out.WriteByte('\n')
	writeSetting("confirm_long_send", "Require confirmation when clicking Send for a long message.")
	writeSetting("long_shift_enter_send", "For /long drafts, Enter inserts a newline and Shift+Enter sends.")
	out.WriteByte('\n')
	writeSetting("cursor_blinking", "Control the composer cursor animation.")
	writeSection("CHATFX")
	writeSetting("chatfx_enabled", "Display ChatFX animations locally.")
	writeSetting("pause_fx_in_menus", "Control background ChatFX simulation while a menu is open. Effect durations continue to elapse.")
	writeSetting("chatfx_suppress_launch_messages", "Hide ChatFX launch notices locally without disabling animations.")
	writeSetting("chatfx_fps", "Target ChatFX rendering frames per second.")
	out.WriteByte('\n')
	writeSetting("chatfx_blocked", "Comma-separated list of locally blocked ChatFX effects (empty allows all).")
	writeSection("ADVANCED")
	writeSetting("mouse_support", "Enable terminal mouse input. Ctrl+, opens Settings even when disabled.")
	out.WriteByte('\n')
	writeSetting("color_mode", "Terminal color profile: auto, truecolor, 256, 16, or monochrome.")
	writeSection("THEME")
	writeSetting("background", "Main theme palette.")
	writeSetting("text_color", "")
	writeSetting("border_color", "")
	writeSetting("accent_color", "")
	writeSetting("hover_text_color", "")
	writeSetting("muted_text_color", "")
	writeSetting("mention_background_color", "")
	writeSetting("selection_background_color", "")
	return out.String()
}

// configFileValues returns every setting managed by Config in stable file order.
// Legacy aliases are updated in place when present, rather than adding duplicate
// modern keys to an otherwise user-maintained config file.
func themeConfigFileValues(theme Theme) []configFileEntry {
	return []configFileEntry{
		{key: "background", value: strconv.Quote(theme.Background)},
		{key: "text_color", value: strconv.Quote(theme.TextColor)},
		{key: "border_color", value: strconv.Quote(theme.BorderColor)},
		{key: "accent_color", value: strconv.Quote(theme.AccentColor)},
		{key: "hover_text_color", value: strconv.Quote(theme.HoverTextColor)},
		{key: "muted_text_color", value: strconv.Quote(theme.MutedTextColor)},
		{key: "mention_background_color", value: strconv.Quote(theme.MentionBackgroundColor)},
		{key: "selection_background_color", value: strconv.Quote(theme.SelectionBackgroundColor)},
	}
}

func configFileValues(cfg Config) []configFileEntry {
	entries := []configFileEntry{
		{key: "name", value: strconv.Quote(cfg.Name)},
		{key: "user_color", value: strconv.Quote(cfg.UserColor)},
		{key:"show_startup_splash",value:strconv.FormatBool(cfg.ShowStartupSplash)},
		{key:"random_splash_logo",value:strconv.FormatBool(!cfg.FixedSplashLogo)},
		{key:"Zealot_logo",value:strconv.Itoa(cfg.ZealotLogo)},
		{key:"lines_per_scroll",value:strconv.Itoa(cfg.scrollLines())},
		{key:"show_keyboard_shortcuts",value:strconv.FormatBool(!cfg.HideKeyboardShortcuts)},
		{key:"show_scrollbars",value:strconv.FormatBool(!cfg.HideScrollbars)},
		{key:"compact_mode",value:strconv.Quote(cfg.compactModeValue())},
		{key:"compact_hide_timestamps",value:strconv.FormatBool(cfg.HideCompactTimestamps)},
		{key: "bell", value: optionsBellValue(cfg)},
		{key:"show_timestamps",value:strconv.FormatBool(!cfg.HideTimestamps)},
		{key:"timestamp_12_hour",value:strconv.FormatBool(cfg.TwelveHourTime)},
		{key:"timestamp_offset_minutes",value:strconv.Itoa(cfg.TimeOffsetMinutes)},
		{key:"highlight_mentions",value:strconv.FormatBool(!cfg.DisableMentionHighlight)},
		{key:"highlight_hovered_messages",value:strconv.FormatBool(!cfg.DisableHoverHighlight)},
		{key:"suppress_rainbow_colors",value:strconv.FormatBool(cfg.SuppressRainbow)},
		{key:"monochrome_names",value:strconv.FormatBool(cfg.MonochromeNames)},
		{key:"confirm_quit",value:strconv.FormatBool(!cfg.QuitWithoutConfirm)},
		{key: "input_height", value: strconv.Itoa(cfg.InputHeight)},
		{key: "adaptive_height", value: strconv.FormatBool(cfg.AdaptiveHeight)},
		{key: "height_max_percent", value: strconv.Itoa(cfg.HeightMaxPercent)},
		{key:"adapt_only_long",value:strconv.FormatBool(cfg.AdaptOnlyLong)},
		{key:"confirm_long_send",value:strconv.FormatBool(cfg.ConfirmLongSend)},
		{key:"long_shift_enter_send",value:strconv.FormatBool(cfg.LongShiftEnterSend)},
		{key:"cursor_blinking",value:strconv.FormatBool(!cfg.DisableCursorBlink)},
		{key:"chatfx_enabled",value:strconv.FormatBool(!cfg.FXDisabled)},
		{key:"pause_fx_in_menus",value:strconv.FormatBool(!cfg.KeepFXRunningInMenus)},
		{key:"chatfx_suppress_launch_messages",value:strconv.FormatBool(cfg.FXSuppressLaunchMessages)},
		{key:"chatfx_fps",value:strconv.Itoa(cfg.FXFPS)},
		{key:"chatfx_blocked",value:strconv.Quote(optionsBlockedEffects(cfg.FXBlocked))},
		{key:"mouse_support",value:strconv.FormatBool(!cfg.DisableMouse)},
		{key:"color_mode",value:strconv.Quote(normalizeColorMode(cfg.ColorMode))},
	}
	return append(entries, themeConfigFileValues(cfg.Theme)...)
}

type configFileEntry struct {
	key   string
	value string
}

// configKeyCanonical maps older setting names onto their current Config field.
func configKeyCanonical(key string) string {
	switch key {
	case "zealot_logo": return "Zealot_logo"
	case "adaptive_input":
		return "adaptive_height"
	case "input_max_percent":
		return "height_max_percent"
	default:
		return key
	}
}

// tomlCommentOffset finds a TOML comment marker outside a quoted string.
func tomlCommentOffset(value string) int {
	var quote byte
	escaped := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if quote == '"' && escaped {
			escaped = false
			continue
		}
		if quote == '"' && ch == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		if ch == '#' {
			return i
		}
	}
	return -1
}

// replaceConfigValue changes only the value portion of one assignment. Its
// indentation, spacing around '=', trailing whitespace, and inline comment
// remain byte-for-byte intact.
func replaceConfigValue(line string, equals int, value string) string {
	rhs := line[equals+1:]
	comment := ""
	if offset := tomlCommentOffset(rhs); offset >= 0 {
		comment = rhs[offset:]
		rhs = rhs[:offset]
	}
	leading := rhs[:len(rhs)-len(strings.TrimLeft(rhs, " \t"))]
	trimmedRight := strings.TrimRight(rhs, " \t")
	trailing := rhs[len(trimmedRight):]
	return line[:equals+1] + leading + value + trailing + comment
}

// updateConfigValues refreshes only the supplied settings while retaining the
// user's layout and all comments/unknown keys. It also fills in settings absent
// from older configs, using the same defaults already present in Config.
func updateConfigValues(contents string, entries []configFileEntry) string {
	values := make(map[string]string, len(entries))
	for _, entry := range entries {
		values[entry.key] = entry.value
	}

	present := make(map[string]bool, len(entries))
	var output strings.Builder
	for _, rawLine := range strings.SplitAfter(contents, "\n") {
		if rawLine == "" {
			continue
		}
		ending := ""
		line := rawLine
		if strings.HasSuffix(line, "\n") {
			line = strings.TrimSuffix(line, "\n")
			ending = "\n"
		}
		if strings.HasSuffix(line, "\r") {
			line = strings.TrimSuffix(line, "\r")
			ending = "\r" + ending
		}

		equals := strings.IndexByte(line, '=')
		if equals >= 0 {
			key := strings.TrimSpace(line[:equals])
			canonical := configKeyCanonical(key)
			if value, managed := values[canonical]; managed {
				line = replaceConfigValue(line, equals, value)
				present[canonical] = true
			}
		}
		output.WriteString(line)
		output.WriteString(ending)
	}

	var missing []configFileEntry
	for _, entry := range entries {
		if !present[entry.key] {
			missing = append(missing, entry)
		}
	}
	if len(missing) > 0 {
		current := output.String()
		if current != "" && !strings.HasSuffix(current, "\n") {
			output.WriteByte('\n')
		}
		if current != "" {
			output.WriteByte('\n')
		}
		output.WriteString("# Settings added by Zealot.\n")
		for _, entry := range missing {
			if comment:=configSettingComment(entry.key);comment!=""{output.WriteString(comment+"\n")}
			output.WriteString(entry.key)
			output.WriteString(" = ")
			output.WriteString(entry.value)
			output.WriteByte('\n')
		}
	}
	return output.String()
}

// saveConfig updates managed values in place instead of rebuilding the file.
// This keeps comments, custom settings, and formatting intact when commands
// such as /rename and /color persist a change.
func saveConfigValues(entries []configFileEntry) error {
	path := configPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		contents = []byte(defaultConfigFile())
	}
	updated := updateConfigValues(string(contents), entries)
	return os.WriteFile(path, []byte(updated), 0600)
}

// saveConfig retains the full-config helper for config migration and tests.
// Runtime actions should use the narrower helpers below to avoid touching
// unrelated values at all.
func saveConfig(cfg Config) error {
	return saveConfigValues(configFileValues(cfg))
}

func saveConfigName(name string) error {
	return saveConfigValues([]configFileEntry{{key: "name", value: strconv.Quote(name)}})
}

func saveConfigUserColor(color string) error {
	return saveConfigValues([]configFileEntry{{key: "user_color", value: strconv.Quote(color)}})
}

func saveThemeConfig(theme Theme) error {
	return saveConfigValues(themeConfigFileValues(theme))
}

func normalizeUserColor(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "#") {
		if len(value) != 7 {
			return "", false
		}
		if _, err := strconv.ParseUint(value[1:], 16, 24); err != nil {
			return "", false
		}
		return strings.ToUpper(value), true
	}
	if len(value) == 6 {
		if _, err := strconv.ParseUint(value, 16, 24); err == nil {
			return "#" + strings.ToUpper(value), true
		}
	}
	n, err := strconv.Atoi(value)
	if err == nil && n >= 0 && n <= 255 {
		return value, true
	}
	return "", false
}

func validUserColor(value string) bool {
	// Stored themes still use canonical #RRGGBB strings or ANSI indices.
	// The editor separately accepts bare six-digit hex and normalizes it.
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "#") {
		if len(value) != 7 {
			return false
		}
		_, err := strconv.ParseUint(value[1:], 16, 24)
		return err == nil
	}
	n, err := strconv.Atoi(value)
	return err == nil && n >= 0 && n <= 255
}


// ensureThemeColorsInConfig appends newly introduced palette keys that are
// absent from an older config. It preserves existing values, comments, and
// unrelated settings instead of rewriting the user's file.
func ensureThemeColorsInConfig(path string, contents []byte, theme Theme) error {
	present := make(map[string]bool)
	for _, line := range strings.Split(string(contents), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			present[strings.TrimSpace(parts[0])] = true
		}
	}

	entries := []struct {
		key   string
		value string
	}{
		{key: "background", value: theme.Background},
		{key: "text_color", value: theme.TextColor},
		{key: "border_color", value: theme.BorderColor},
		{key: "accent_color", value: theme.AccentColor},
		{key: "hover_text_color", value: theme.HoverTextColor},
		{key: "muted_text_color", value: theme.MutedTextColor},
		{key: "mention_background_color", value: theme.MentionBackgroundColor},
		{key: "selection_background_color", value: theme.SelectionBackgroundColor},
	}

	var missing []string
	for _, entry := range entries {
		if !present[entry.key] {
			missing = append(missing, fmt.Sprintf("%s = %q", entry.key, entry.value))
		}
	}
	if len(missing) == 0 {
		return nil
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("open config to add missing theme colors: %w", err)
	}
	defer file.Close()

	if _, err := fmt.Fprintln(file, "\n# Theme colors added by Zealot."); err != nil {
		return fmt.Errorf("write theme config migration comment: %w", err)
	}
	for _, line := range missing {
		if _, err := fmt.Fprintln(file, line); err != nil {
			return fmt.Errorf("write missing theme config key: %w", err)
		}
	}
	return nil
}

// A zero-value Config (including older test fixtures) keeps the historic default.
func (cfg Config) scrollLines() int {
	if cfg.LinesPerScroll == 0 {return 3}
	return min(99,max(1,cfg.LinesPerScroll))
}

func (cfg Config) compactModeValue() string {
	switch cfg.CompactMode {case "on","off":return cfg.CompactMode;default:return "resize"}
}
func (m model) compactMode(width int) bool {
	switch m.cfg.compactModeValue(){case "on":return true;case "off":return false;default:return width<=48}
}

func configSettingComment(key string) string {
	lines:=strings.Split(defaultConfigFile(),"\n")
	for i,line:=range lines{
		if strings.HasPrefix(line,key+" = ") && i>0 && strings.HasPrefix(lines[i-1],"# "){return lines[i-1]}
	}
	return ""
}
