package main

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// scaleScrollbarPosition maps one integer scrollbar range to another using
// nearest-integer rounding. Using truncation in both directions caused the
// one-cell thumb to render one track row away from the position the pointer
// selected, making the chat jump while the thumb appeared not to move.
func scaleScrollbarPosition(position, sourceMax, destinationMax int) int {
	if sourceMax <= 0 || destinationMax <= 0 {
		return 0
	}
	position = min(max(position, 0), sourceMax)
	numerator := int64(position) * int64(destinationMax)
	return int((numerator + int64(sourceMax)/2) / int64(sourceMax))
}

var splashLogos = [][]string{
	{
		"#########    #########    ..#####..    ###......    .#######.    #########",
		"......###    ###......    .###.###.    ###......    ###...###    ....###..",
		".....###.    ###......    ###...###    ###......    ###...###    ....###..",
		"....###..    ########.    #########    ###......    ###...###    ....###..",
		"..###....    ###......    ###...###    ###......    ###...###    ....###..",
		".###.....    ###......    ###...###    ###......    ###...###    ....###..",
		"#########    #########    ###...###    #########    .#######.    ....###..",
	},
	{
		"$$$$$$$$\\                    $$\\            $$\\     ",
		"\\____$$  |                   $$ |           $$ |    ",
		"    $$  / $$$$$$\\   $$$$$$\\  $$ | $$$$$$\\ $$$$$$\\   ",
		"   $$  / $$  __$$\\  \\____$$\\ $$ |$$  __$$\\\\_$$  _|  ",
		"  $$  /  $$$$$$$$ | $$$$$$$ |$$ |$$ /  $$ | $$ |    ",
		" $$  /   $$   ____|$$  __$$ |$$ |$$ |  $$ | $$ |$$\\ ",
		"$$$$$$$$\\\\$$$$$$$\\ \\$$$$$$$ |$$ |\\$$$$$$  | \\$$$$  |",
		"\\________|\\_______| \\_______|\\__| \\______/   \\____/ ",
	},
	{
		"███████╗███████╗ █████╗ ██╗      ██████╗ ████████╗",
		"╚══███╔╝██╔════╝██╔══██╗██║     ██╔═══██╗╚══██╔══╝",
		"  ███╔╝ █████╗  ███████║██║     ██║   ██║   ██║   ",
		" ███╔╝  ██╔══╝  ██╔══██║██║     ██║   ██║   ██║   ",
		"███████╗███████╗██║  ██║███████╗╚██████╔╝   ██║   ",
		"╚══════╝╚══════╝╚═╝  ╚═╝╚══════╝ ╚═════╝    ╚═╝                                                   ",
	},
	{
		"░▒▓████████▓▒░▒▓████████▓▒░░▒▓██████▓▒░░▒▓█▓▒░      ░▒▓██████▓▒░▒▓████████▓▒░ ",
		"       ░▒▓█▓▒░▒▓█▓▒░      ░▒▓█▓▒░░▒▓█▓▒░▒▓█▓▒░     ░▒▓█▓▒░░▒▓█▓▒░ ░▒▓█▓▒░     ",
		"     ░▒▓██▓▒░░▒▓█▓▒░      ░▒▓█▓▒░░▒▓█▓▒░▒▓█▓▒░     ░▒▓█▓▒░░▒▓█▓▒░ ░▒▓█▓▒░     ",
		"   ░▒▓██▓▒░  ░▒▓██████▓▒░ ░▒▓████████▓▒░▒▓█▓▒░     ░▒▓█▓▒░░▒▓█▓▒░ ░▒▓█▓▒░     ",
		" ░▒▓██▓▒░    ░▒▓█▓▒░      ░▒▓█▓▒░░▒▓█▓▒░▒▓█▓▒░     ░▒▓█▓▒░░▒▓█▓▒░ ░▒▓█▓▒░     ",
		"░▒▓█▓▒░      ░▒▓█▓▒░      ░▒▓█▓▒░░▒▓█▓▒░▒▓█▓▒░     ░▒▓█▓▒░░▒▓█▓▒░ ░▒▓█▓▒░     ",
		"░▒▓████████▓▒░▒▓████████▓▒░▒▓█▓▒░░▒▓█▓▒░▒▓████████▓▒░▒▓██████▓▒░  ░▒▓█▓▒░                                                                             ",
	},
	{
		" ________  _______   ________  ___       ________  _________   ",
		"|\\_____  \\|\\  ___ \\ |\\   __  \\|\\  \\     |\\   __  \\|\\___   ___\\ ",
		" \\|___/  /\\ \\   __/|\\ \\  \\|\\  \\ \\  \\    \\ \\  \\|\\  \\|___ \\  \\_| ",
		"     /  / /\\ \\  \\_|/_\\ \\   __  \\ \\  \\    \\ \\  \\\\\\  \\   \\ \\  \\  ",
		"    /  /_/__\\ \\  \\_|\\ \\ \\  \\ \\  \\ \\  \\____\\ \\  \\\\\\  \\   \\ \\  \\ ",
		"   |\\________\\ \\_______\\ \\__\\ \\__\\ \\_______\\ \\_______\\   \\ \\__\\",
		"    \\|_______|\\|_______|\\|__|\\|__|\\|_______|\\|_______|    \\|__|                                                             ",
	},
	{
		" ███████████                    ████            █████   ",
		"▒█▒▒▒▒▒▒███                    ▒▒███           ▒▒███    ",
		"▒     ███▒    ██████   ██████   ▒███   ██████  ███████  ",
		"     ███     ███▒▒███ ▒▒▒▒▒███  ▒███  ███▒▒███▒▒▒███▒   ",
		"    ███     ▒███████   ███████  ▒███ ▒███ ▒███  ▒███    ",
		"  ████     █▒███▒▒▒   ███▒▒███  ▒███ ▒███ ▒███  ▒███ ███",
		" ███████████▒▒██████ ▒▒████████ █████▒▒██████   ▒▒█████ ",
		"▒▒▒▒▒▒▒▒▒▒▒  ▒▒▒▒▒▒   ▒▒▒▒▒▒▒▒ ▒▒▒▒▒  ▒▒▒▒▒▒     ▒▒▒▒▒ ",
	},
	{
		"::::::::: ::::::::::     :::     :::        :::::::: ::::::::::: ",
		"     :+:  :+:          :+: :+:   :+:       :+:    :+:    :+:     ",
		"    +:+   +:+         +:+   +:+  +:+       +:+    +:+    +:+     ",
		"   +#+    +#++:++#   +#++:++#++: +#+       +#+    +:+    +#+     ",
		"  +#+     +#+        +#+     +#+ +#+       +#+    +#+    +#+     ",
		" #+#      #+#        #+#     #+# #+#       #+#    #+#    #+#     ",
		"######### ########## ###     ### ########## ########     ###     ",
	},
	{
		"      ::::::::: ::::::::::     :::     :::        :::::::: ::::::::::: ",
		"          :+:  :+:          :+: :+:   :+:       :+:    :+:    :+:      ",
		"        +:+   +:+         +:+   +:+  +:+       +:+    +:+    +:+       ",
		"      +#+    +#++:++#   +#++:++#++: +#+       +#+    +:+    +#+        ",
		"    +#+     +#+        +#+     +#+ +#+       +#+    +#+    +#+         ",
		"  #+#      #+#        #+#     #+# #+#       #+#    #+#    #+#          ",
		"######### ########## ###     ### ########## ########     ###           ",
	},
	{
		"  ____         _     _   ",
		" |_  /___ __ _| |___| |_ ",
		"  / // -_) _` | / _ \\  _|",
		" /___\\___\\__,_|_\\___/\\__|",
	},
	{
		"'########:'########::::'###::::'##::::::::'#######::'########:",
		"..... ##:: ##.....::::'## ##::: ##:::::::'##.... ##:... ##..::",
		":::: ##::: ##::::::::'##:. ##:: ##::::::: ##:::: ##:::: ##::::",
		"::: ##:::: ######:::'##:::. ##: ##::::::: ##:::: ##:::: ##::::",
		":: ##::::: ##...:::: #########: ##::::::: ##:::: ##:::: ##::::",
		": ##:::::: ##::::::: ##.... ##: ##::::::: ##:::: ##:::: ##::::",
		" ########: ########: ##:::: ##: ########:. #######::::: ##::::",
		"........::........::..:::::..::........:::.......::::::..:::::",
	},
	{
		" sdSSSSSSSbs    sSSs   .S_SSSs    S.        sSSs_sSSs    sdSS_SSSSSSbs  ",
		" YSSSSSSSS%S   d%%SP  .SS~SSSSS   SS.      d%%SP~YS%%b   YSSS~S%SSSSSP  ",
		"        S%S   d%S'    S%S   SSSS  S%S     d%S'     `S%b       S%S       ",
		"       S&S    S%S     S%S    S%S  S%S     S%S       S%S       S%S       ",
		"      S&S     S&S     S%S SSSS%S  S&S     S&S       S&S       S&S       ",
		"      S&S     S&S_Ss  S&S  SSS%S  S&S     S&S       S&S       S&S       ",
		"     S&S      S&S~SP  S&S    S&S  S&S     S&S       S&S       S&S       ",
		"    S*S       S&S     S&S    S&S  S&S     S&S       S&S       S&S       ",
		"   S*S        S*b     S*S    S&S  S*b     S*b       d*S       S*S       ",
		" .s*S         S*S.    S*S    S*S  S*S.    S*S.     .S*S       S*S       ",
		" sY*SSSSSSSP   SSSbs  S*S    S*S   SSSbs   SSSbs_sdSSS        S*S       ",
		"sY*SSSSSSSSP    YSSP  SSS    S*S    YSSP    YSSP~YSSY         S*S       ",
		"                             SP                               SP        ",
		"                             Y                                Y          ",
	},
	{
		"                              ,,                 ",
		"MMM\"\"\"AMV                   `7MM           mm    ",
		"M'   AMV                      MM           MM    ",
		"'   AMV    .gP\"Ya   ,6\"Yb.    MM  ,pW\"Wq.mmMMmm  ",
		"   AMV    ,M'   Yb 8)   MM    MM 6W'   `Wb MM    ",
		"  AMV   , 8M\"\"\"\"\"\"  ,pm9MM    MM 8M     M8 MM    ",
		" AMV   ,M YM.    , 8M   MM    MM YA.   ,A9 MM    ",
		"AMVmmmmMM  `Mbmmd' `Moo9^Yo..JMML.`Ybmd9'  `Mbmo                                     ",
	},
	{
		"    _/_/_/_/_/                      _/              _/      ",
		"         _/      _/_/      _/_/_/  _/    _/_/    _/_/_/_/   ",
		"      _/      _/_/_/_/  _/    _/  _/  _/    _/    _/        ",
		"   _/        _/        _/    _/  _/  _/    _/    _/         ",
		"_/_/_/_/_/    _/_/_/    _/_/_/  _/    _/_/        _/_/      ",
	},
	{
		"M\"\"\"\"\"\"\"\"`M                   dP            dP   ",
		"Mmmmmm   .M                   88            88   ",
		"MMMMP  .MMM .d8888b. .d8888b. 88 .d8888b. d8888P ",
		"MMP  .MMMMM 88ooood8 88'  `88 88 88'  `88   88   ",
		"M' .MMMMMMM 88.  ... 88.  .88 88 88.  .88   88   ",
		"M         M `88888P' `88888P8 dP `88888P'   dP   ",
		"MMMMMMMMMMM                                                                       ",
	},
	{
		"@@@@@@@@  @@@@@@@@   @@@@@@   @@@        @@@@@@   @@@@@@@  ",
		"@@@@@@@@  @@@@@@@@  @@@@@@@@  @@@       @@@@@@@@  @@@@@@@  ",
		"     @@!  @@!       @@!  @@@  @@!       @@!  @@@    @@!    ",
		"    !@!   !@!       !@!  @!@  !@!       !@!  @!@    !@!    ",
		"   @!!    @!!!:!    @!@!@!@!  @!!       @!@  !@!    @!!    ",
		"  !!!     !!!!!:    !!!@!!!!  !!!       !@!  !!!    !!!    ",
		" !!:      !!:       !!:  !!!  !!:       !!:  !!!    !!:    ",
		":!:       :!:       :!:  !:!   :!:      :!:  !:!    :!:    ",
		" :: ::::   :: ::::  ::   :::   :: ::::  ::::: ::     ::    ",
		": :: : :  : :: ::    :   : :  : :: : :   : :  :      :     ",
	},
	{
		" +-+-+-+-+-+-+",
		" |Z|e|a|l|o|t|",
		" +-+-+-+-+-+-+",
	},
	{
		" ________    _______       __      ___        ______  ___________  ",
		"(\"      \"\\  /\"     \"|     /\"\"\\    |\"  |      /    \" \\(\"     _   \") ",
		" \\___/   :)(: ______)    /    \\   ||  |     // ____  \\)__/  \\\\__/  ",
		"   /  ___/  \\/    |     /' /\\  \\  |:  |    /  /    ) :)  \\\\_ /     ",
		"  //  \\__   // ___)_   //  __'  \\  \\  |___(: (____/ //   |.  |     ",
		" (:   / \"\\ (:      \"| /   /  \\\\  \\( \\_|:  \\\\        /    \\:  |     ",
		"  \\_______) \\_______)(___/    \\___)\\_______)\\\"_____/      \\__|     ",
	},
	{
		"__/\\\\\\\\\\\\\\\\\\\\\\\\\\\\\\________________________________/\\\\\\\\\\\\________________________________        ",
		" _\\////////////\\\\\\________________________________\\////\\\\\\________________________________       ",
		"  ___________/\\\\\\/____________________________________\\/\\\\\\______________________/\\\\\\______      ",
		"   _________/\\\\\\/_________/\\\\\\\\\\\\\\\\___/\\\\\\\\\\\\\\\\\\_______\\/\\\\\\________/\\\\\\\\\\_____/\\\\\\\\\\\\\\\\\\\\\\_     ",
		"    _______/\\\\\\/_________/\\\\\\/////\\\\\\_\\////////\\\\\\______\\/\\\\\\______/\\\\\\///\\\\\\__\\////\\\\\\////__    ",
		"     _____/\\\\\\/__________/\\\\\\\\\\\\\\\\\\\\\\____/\\\\\\\\\\\\\\\\\\\\_____\\/\\\\\\_____/\\\\\\__\\//\\\\\\____\\/\\\\\\______   ",
		"      ___/\\\\\\/___________\\//\\\\///////____/\\\\\\/////\\\\\\_____\\/\\\\\\____\\//\\\\\\__/\\\\\\_____\\/\\\\\\_/\\\\__  ",
		"       __/\\\\\\\\\\\\\\\\\\\\\\\\\\\\\\__\\//\\\\\\\\\\\\\\\\\\\\_\\//\\\\\\\\\\\\\\\\/\\\\__/\\\\\\\\\\\\\\\\\\__\\///\\\\\\\\\\/______\\//\\\\\\\\\\___ ",
		"        _\\///////////////____\\//////////___\\////////\\//__\\/////////_____\\/////_________\\/////____",
	},
	{
		" ______     ______     ______     __         ______     ______  ",
		"/\\___  \\   /\\  ___\\   /\\  __ \\   /\\ \\       /\\  __ \\   /\\__  _\\ ",
		"\\/_/  /__  \\ \\  __\\   \\ \\  __ \\  \\ \\ \\____  \\ \\ \\/\\ \\  \\/_/\\ \\/ ",
		"  /\\_____\\  \\ \\_____\\  \\ \\_\\ \\_\\  \\ \\_____\\  \\ \\_____\\    \\ \\_\\ ",
		"  \\/_____/   \\/_____/   \\/_/\\/_/   \\/_____/   \\/_____/     \\/_/ ",
	},
	{
		".%%%%%%..%%%%%%...%%%%...%%.......%%%%...%%%%%%.",
		"....%%...%%......%%..%%..%%......%%..%%....%%...",
		"...%%....%%%%....%%%%%%..%%......%%..%%....%%...",
		"..%%.....%%......%%..%%..%%......%%..%%....%%...",
		".%%%%%%..%%%%%%..%%..%%..%%%%%%...%%%%.....%%...",
		"................................................",
	},
}

// cycleSplashLogo chooses a different logo each time the splash opens or
// its artwork is clicked; additional designs can be added to splashLogos.
func (m *model) cycleSplashLogo() {
	if m.cfg.FixedSplashLogo {return}
	if len(splashLogos) < 2 {
		m.splashLogoIndex = 0
		return
	}
	m.splashLogoIndex = (m.splashLogoIndex + 1 + rand.IntN(len(splashLogos)-1)) % len(splashLogos)
	m.splashScroll = 0
}

func (m model) activeSplashLogo() []string {
	return splashLogos[min(max(0,m.splashLogoIndex),len(splashLogos)-1)]
}

// splashLogoLayout centers artwork as one block rather than centering every
// row independently (which makes slanted lettering appear shifted).
// Generated trailing padding is excluded from the width calculation.
func splashLogoLeftPadding(logo []string, width int) int {
	blockWidth := 0
	for _, line := range logo {
		blockWidth = max(blockWidth, lipgloss.Width(strings.TrimRight(line, " ")))
	}
	return max(0, (max(1,width)-blockWidth)/2)
}

func splashLogoLayout(logo []string, width int) []string {
	width = max(1, width)
	left := splashLogoLeftPadding(logo, width)
	lines := make([]string, 0, len(logo))
	for _, line := range logo {
		line = strings.TrimRight(line, " ")
		lines = append(lines, strings.Repeat(" ", left)+truncateANSI(line, max(0,width-left)))
	}
	return lines
}

// Click detection uses the same block origin, clipping and viewport scroll
// as the renderer, without treating the outside centering margin as artwork.
func (m model) splashLogoContains(x, y int) bool {
	if !m.splashOpen || m.themesOpen || m.commandsOpen {
		return false
	}
	width := m.chatContentWidth(m.width) // excludes splash scrollbar
	logo := m.activeSplashLogo()
	left := splashLogoLeftPadding(logo, width)
	startX := 1
	if m.sideBordersHidden(m.width) {
		startX = 0
	}
	rows := splashLogoLayout(logo, width)
	for i, line := range rows {
		rowY := 3+i-m.splashScroll
		if y != rowY || y < 2 || y >= 2+m.splashPanelHeight() {
			continue
		}
		return x >= startX+left &&
			x < min(startX+lipgloss.Width(line), m.chatScrollbarX())
	}
	return false
}

func (m model) splashRows() []string {
	logo := m.activeSplashLogo()
	width := m.chatContentWidth(m.width)
	center := func(value string) string {
		value = truncateANSI(value, width)
		padding := max(0, (width-lipgloss.Width(value))/2)
		return strings.Repeat(" ", padding) + value
	}

	room := roomDisplayName(RoomInfo{Name:m.room})
	if !m.roomExplicit {
		room = "default"
	}

	rows := []string{""}
	for _, line := range splashLogoLayout(logo,width) {
		rows = append(rows, m.styles.accent.Render(line))
	}
	rows = append(rows, "")
	rows = append(rows, m.styles.app.Render(center(appVersion)))
	rows = append(rows, "")
	rows = append(rows, center(m.styles.app.Render("Connected to: ")+m.styles.accent.Render(room)))
	historyStatus := "FALSE"
	if m.historyEnabled {
		historyStatus = "TRUE"
	}
	rows = append(rows, center(m.styles.app.Render("History Enabled: ")+m.styles.accent.Render(historyStatus)))
	rows = append(rows, center(m.styles.app.Render("Online users: ")+m.styles.accent.Render(fmt.Sprint(m.onlineCount))))
	rows = append(rows, "")
	rows = append(rows, m.styles.accent.Render(center("[ROOM]")))
	rows = append(rows, m.styles.accent.Render(center("[COMMANDS]")))
	rows = append(rows, m.styles.accent.Render(center("[THEMES]")))
	rows = append(rows, m.styles.accent.Render(center("[SETTINGS]")))
	return rows
}

// splashThemesButtonContains reports whether a click lands on the centered
// [THEMES] action, accounting for the splash's vertical scroll offset.
func (m model) splashCommandsButtonContains(x, y int) bool {
	button := "[COMMANDS]"
	row := len(m.splashRows())-3
	screenY := 2+row-m.splashScroll
	left := 0
	if !m.sideBordersHidden(m.width) { left = 1 }
	startX := left+max(0,(m.chatContentWidth(m.width)-lipgloss.Width(button))/2)
	return m.splashOpen && !m.themesOpen && !m.commandsOpen &&
		y == screenY && x >= startX && x < startX+lipgloss.Width(button)
}

func (m model) splashThemesButtonContains(x, y int) bool {
	button := "[THEMES]"
	row := len(m.splashRows()) - 2
	screenY := 2 + row - m.splashScroll // chat pane's top border and first content row
	left := 0
	if !m.sideBordersHidden(m.width) { left = 1 }
	startX := left+max(0, (m.chatContentWidth(m.width)-lipgloss.Width(button))/2)
	return y == screenY && x >= startX && x < startX+lipgloss.Width(button)
}

func (m model) splashPanelHeight() int {
	return max(1, m.messageHeight())
}

func (m model) maxSplashScroll() int {
	return max(0, len(m.splashRows())-m.splashPanelHeight())
}

func (m *model) clampSplashScroll() {
	if m.splashScroll < 0 { m.splashScroll = 0 }
	if maxScroll := m.maxSplashScroll(); m.splashScroll > maxScroll { m.splashScroll = maxScroll }
}

func (m model) splashScrollbarThumb() (top, thumbHeight, trackHeight int) {
	return m.splashScrollbarThumbForRowCount(len(m.splashRows()))
}

func (m model) splashScrollbarThumbForRowCount(total int) (top, thumbHeight, trackHeight int) {
	visible := m.splashPanelHeight()
	trackHeight = visible - 2
	if trackHeight < 1 { trackHeight = 1 }
	if total <= visible { return 0, trackHeight, trackHeight }
	thumbHeight = visible * trackHeight / total
	if thumbHeight < 1 { thumbHeight = 1 }
	if thumbHeight > trackHeight { thumbHeight = trackHeight }
	maxTop := trackHeight - thumbHeight
	if maxScroll := total - visible; maxScroll > 0 {
		top = scaleScrollbarPosition(m.splashScroll, maxScroll, maxTop)
	}
	return
}

func (m *model) setSplashScrollFromThumbTop(top int) {
	_, thumbHeight, trackHeight := m.splashScrollbarThumb()
	maxTop := trackHeight - thumbHeight
	if top < 0 { top = 0 }
	if top > maxTop { top = maxTop }
	if maxTop > 0 {
		m.splashScroll = scaleScrollbarPosition(top, maxTop, m.maxSplashScroll())
	} else {
		m.splashScroll = 0
	}
	m.clampSplashScroll()
}

func (m *model) setSplashScrollFromTrack(trackPosition int) {
	_, thumbHeight, trackHeight := m.splashScrollbarThumb()
	if trackPosition < 0 { trackPosition = 0 }
	if trackPosition >= trackHeight { trackPosition = trackHeight - 1 }
	m.setSplashScrollFromThumbTop(trackPosition - thumbHeight/2)
}

func (m model) splashScrollbarHoldCmd(generation int) tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg {
		return splashScrollbarHoldMsg{generation: generation}
	})
}

// usersPanelHeight is the available inner height for the online roster.
func (m model) usersPanelHeight() int {
	// The roster heading takes one row in the existing chat viewport.
	return max(1, m.messageHeight()-1)
}

// Use a literal marker when the terminal cannot distinguish the muted
// foreground. Keep wrapping and click geometry based on the displayed name.
func (m model) rosterDisplayName(user User) string {
	if user.Away && m.desiredColorProfile() == colorprofile.ASCII {
		return "*" + user.Name
	}
	return user.Name
}

// userRowCount calculates the roster height without formatting every user.
// Scroll clamping and scrollbar geometry need only this count, not rendered rows.
func (m model) userRowCount() int {
	if len(m.onlineUsers) == 0 {
		return 1
	}
	width := m.width - 12 + (1-m.scrollbarColumns())
	if width < 8 {
		width = 8
	}
	nameWidth := max(1, width-5)
	total := 0
	for _, user := range m.onlineUsers {
		parts := wrapText(m.rosterDisplayName(user), nameWidth)
		if len(parts) == 0 {
			total++
		} else {
			total += len(parts)
		}
	}
	return total
}

// userRows remains available for callers that need the complete rendered list.
func (m model) userRows() []string {
	return m.userRowsRange(0, m.userRowCount())
}

// userRowsRange formats only the requested visible rows. A large room roster
// should not require styling and allocating off-screen users on every redraw.
func (m model) userRowsRange(start, end int) []string {
	if start < 0 {
		start = 0
	}
	if end <= start {
		return nil
	}
	if len(m.onlineUsers) == 0 {
		if start == 0 {
			return []string{m.styles.system.Render("  Nobody else is here yet.")}
		}
		return nil
	}

	width := m.width - 12 + (1-m.scrollbarColumns())
	if width < 8 {
		width = 8
	}
	nameWidth := max(1, width-5)
	rows := make([]string, 0, end-start)
	rowIndex := 0
	for _, user := range m.onlineUsers {
		parts := wrapText(m.rosterDisplayName(user), nameWidth)
		if len(parts) == 0 {
			parts = []string{m.rosterDisplayName(user)}
		}
		rowEnd := rowIndex + len(parts)
		if rowEnd > start && rowIndex < end {
			style := lipgloss.NewStyle().
				Foreground(lipgloss.Color(m.displayUsernameColor(user.Color))).
				Background(lipgloss.Color(m.cfg.Theme.Background)).
				Bold(true)
			marker := ""
			switch {
			case user.Away:
				style = style.Foreground(lipgloss.Color(m.cfg.Theme.MutedTextColor)).Bold(false)
			case m.userActivity[user.Name] > 0 && m.usersFrame%2 == 0:
				marker = " [!]"
			case user.Typing:
				frames := []string{"·  ", "·· ", "···", " ··", "  ·"}
				marker = " " + frames[m.usersFrame%len(frames)]
				style = lipgloss.NewStyle().
					Foreground(lipgloss.Color(m.cfg.Theme.AccentColor)).
					Background(lipgloss.Color(m.cfg.Theme.Background)).
					Bold(true)
			}
			for i, part := range parts {
				if rowIndex >= start && rowIndex < end {
					text := part
					if i == len(parts)-1 {
						text += marker
					}
					rows = append(rows, "    "+style.Render(text))
				}
				rowIndex++
				if rowIndex >= end {
					return rows
				}
			}
		} else {
			rowIndex = rowEnd
			if rowIndex >= end {
				break
			}
		}
	}
	return rows
}

// userNameAt maps a click in the online roster back to the username rendered
// on that row. Wrapped usernames remain clickable across all of their rows.
func (m model) userNameAt(x, y int) string {
	if !m.usersOpen || y < 3 || x < 0 || x >= m.chatScrollbarX() {
		return ""
	}
	left := 0
	if !m.sideBordersHidden(m.width) {
		left = 1
	}
	localX := x - left
	if localX < 4 {
		return ""
	}
	width := m.width - 12 + (1-m.scrollbarColumns())
	if width < 8 {
		width = 8
	}
	nameWidth := max(1, width-5)
	targetRow := m.usersScroll + y - 3
	row := 0
	for _, user := range m.onlineUsers {
		parts := wrapText(m.rosterDisplayName(user), nameWidth)
		if len(parts) == 0 {
			parts = []string{m.rosterDisplayName(user)}
		}
		for _, part := range parts {
			partWidth := lipgloss.Width(part)
			if row == targetRow && localX >= 4 && localX < 4+partWidth {
				return user.Name
			}
			row++
		}
		if row > targetRow {
			break
		}
	}
	return ""
}

// usersAnimationActive prevents a permanently scheduled redraw loop when the
// roster is open but nobody is typing and there is no recent activity marker.
func (m model) usersAnimationActive() bool {
	if len(m.userActivity) > 0 {
		return true
	}
	if !m.usersOpen {
		return false
	}
	for _, user := range m.onlineUsers {
		if user.Typing {
			return true
		}
	}
	return false
}

func (m *model) startUsersAnimation() tea.Cmd {
	if m.usersAnimationRunning || !m.usersAnimationActive() {
		return nil
	}
	m.usersAnimationRunning = true
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
		return usersAnimationMsg{}
	})
}

func (m model) usersScrollbarThumb() (top, thumbHeight, trackHeight int) {
	return m.usersScrollbarThumbForRowCount(m.userRowCount())
}

func (m model) usersScrollbarThumbForRowCount(total int) (top, thumbHeight, trackHeight int) {
	visible := m.usersPanelHeight()
	// The heading row carries the top arrow. The final user row carries the
	// bottom arrow, leaving one track cell for each intervening user row.
	trackHeight = visible - 1
	if trackHeight < 1 {
		trackHeight = 1
	}
	if total <= visible {
		return 0, trackHeight, trackHeight
	}
	thumbHeight = visible * trackHeight / total
	if thumbHeight < 1 {
		thumbHeight = 1
	}
	if thumbHeight > trackHeight {
		thumbHeight = trackHeight
	}
	maxTop := trackHeight - thumbHeight
	maxScroll := max(0, total-visible)
	if maxScroll > 0 {
		top = scaleScrollbarPosition(m.usersScroll, maxScroll, maxTop)
	}
	return
}

func (m *model) setUsersScrollFromThumbTop(top int) {
	_, thumbHeight, trackHeight := m.usersScrollbarThumb()
	maxTop := trackHeight - thumbHeight
	if top < 0 { top = 0 }
	if top > maxTop { top = maxTop }
	if maxTop > 0 {
		m.usersScroll = scaleScrollbarPosition(top, maxTop, m.maxUsersScroll())
	} else {
		m.usersScroll = 0
	}
	m.clampUsersScroll()
}

func (m *model) setUsersScrollFromTrack(trackPosition int) {
	_, thumbHeight, trackHeight := m.usersScrollbarThumb()
	if trackPosition < 0 { trackPosition = 0 }
	if trackPosition >= trackHeight { trackPosition = trackHeight - 1 }
	m.setUsersScrollFromThumbTop(trackPosition - thumbHeight/2)
}

func (m model) usersScrollbarHoldCmd(generation int) tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg {
		return usersScrollbarHoldMsg{generation: generation}
	})
}

func (m model) maxUsersScroll() int {
	maxScroll := m.userRowCount() - m.usersPanelHeight()
	if maxScroll < 0 { return 0 }
	return maxScroll
}

func (m *model) clampUsersScroll() {
	if m.usersScroll < 0 { m.usersScroll = 0 }
	if m.usersScroll > m.maxUsersScroll() { m.usersScroll = m.maxUsersScroll() }
}


// -----------------------------------------------------------------------------
// UI layout
// -----------------------------------------------------------------------------

// statusBarVisible keeps the keyboard-shortcut row while the terminal is
// at least 15 rows tall. Below that, the chat and composer get the space.
func (m model) statusBarVisible() bool {
	return !m.cfg.HideKeyboardShortcuts && m.height >= 15
}

// resizeInput recalculates the textarea width and its available height.
// Static mode protects a three-row chat viewport before reducing the composer.
// Adaptive mode keeps two chat rows while allowing the composer to grow.
func (m *model) resizeInput() {
	baseHeight := m.cfg.InputHeight
	if baseHeight < 1 {
		baseHeight = 1
	}
	if baseHeight > 8 {
		baseHeight = 8
	}

	// In static mode, begin giving the chat pane more room as soon as the
	// terminal drops below 17 rows. Reduce the composer by one content row
	// for every terminal row below that threshold, down to its one-row floor.
	// This makes the configured height the starting height, not a hard minimum.
	if !m.adaptiveComposerActive() && baseHeight > 1 {
		rowsBelowThreshold := max(0, 17-m.height)
		baseHeight = max(1, baseHeight-rowsBelowThreshold)
	}

	minChatHeight := 3
	if m.adaptiveComposerActive() {
		minChatHeight = 2
	}

	// Header + borders around the chat and composer. The shortcut row is
	// removed only after the composer has been reduced to one content row.
	fixedChrome := 5
	if m.statusBarVisible() {
		fixedChrome++
	}
	layoutMax := m.height - fixedChrome - minChatHeight
	if layoutMax < 1 {
		layoutMax = 1
	}
	if baseHeight > layoutMax {
		baseHeight = layoutMax
	}

	if m.adaptiveComposerActive() {
		percent := m.cfg.HeightMaxPercent
		if percent < 1 {
			percent = 1
		}
		if percent > 100 {
			percent = 100
		}

		// The percentage applies to the full composer, including its borders.
		maxHeight := (m.height*percent)/100 - 2
		if maxHeight < baseHeight {
			maxHeight = baseHeight
		}
		if maxHeight > layoutMax {
			maxHeight = layoutMax
		}

		m.input.DynamicHeight = true
		m.input.MinHeight = baseHeight
		m.input.MaxHeight = maxHeight
		// MaxHeight controls the visible viewport. Keep the full message
		// editable up to Zealot's existing character limit.
		m.input.MaxContentHeight = maxMessage
	} else {
		m.input.DynamicHeight = false
		m.input.MinHeight = baseHeight
		m.input.MaxHeight = 0
		m.input.MaxContentHeight = 0
		m.input.SetHeight(baseHeight)
	}

	// Preserve the previous narrow-terminal width behavior, but still call
	// SetWidth so DynamicHeight recalculates after a vertical resize.
	width := m.input.Width()
	if m.width >= 20 {
		width = m.width - 6 // Side borders + padding + the two-column first-row prompt.
		if m.sideBordersHidden(m.width) {
			width += 2
		}
	}
	minInputWidth := 10
	if m.replyTargetID != "" {
		width -= len([]rune(replyComposerPrefix))
		minInputWidth = 1
	}
	if width < minInputWidth {
		width = minInputWidth
	}
	m.input.SetWidth(width)
}

func (m model) messageHeight() int {
	// The chat pane takes what remains after the header, composer, borders,
	// and the keyboard-shortcut row when that row is visible.
	inputHeight := m.input.Height()
	if inputHeight < 1 {
		inputHeight = 1
	}
	fixedChrome := 5
	if m.statusBarVisible() {
		fixedChrome++
	}
	h := m.height - inputHeight - fixedChrome
	if h < 2 {
		return 2
	}
	return h
}

func (m *model) appendMessage(packet Packet) {
	m.appendMessages([]Packet{packet})
}

// appendMessages updates indexes and cached rows for a group of packets while
// issuing only one scroll/hover refresh. During history replay this avoids
// repeating the model-level work for every decoded packet.
func (m *model) appendMessages(packets []Packet) {
	if len(packets) == 0 {
		return
	}

	oldScroll := m.scroll
	cacheValid := m.renderCacheValid && m.renderCacheWidth == m.width
	oldLineCount := 0
	if cacheValid {
		oldLineCount = len(m.renderedLines)
	} else if oldScroll > 0 && m.width > 0 {
		// Preserve the reader's position if a cache rebuild is required before
		// applying the batch.
		m.rebuildMessageCache()
		oldLineCount = len(m.renderedLines)
		cacheValid = true
	}

	m.messages = append(m.messages, packets...)
	if m.messageByID == nil || m.replyIDsByMessageID == nil {
		m.rebuildMessageIndexes()
	} else {
		if m.pollIndexByID == nil {
			m.pollIndexByID = make(map[string]int)
		}
		startIndex := len(m.messages) - len(packets)
		for i, packet := range packets {
			m.addMessageToIndexes(packet)
			if packet.Type == "poll_result" && packet.ID != "" {
				m.pollIndexByID[packet.ID] = startIndex + i
			}
		}
	}

	if m.width < 1 {
		m.renderCacheValid = false
		return
	}

	if !cacheValid {
		m.rebuildMessageCache()
		if oldScroll > 0 {
			m.scroll += len(m.renderedLines) - oldLineCount
		}
		m.clampScroll()
		return
	}

	// Existing cached parents need their reply markers refreshed. A parent
	// that is part of this same batch will be rendered with its complete reply
	// list below, so only messages already present in the cache are replaced.
	parents := make(map[string]struct{})
	for _, packet := range packets {
		if (packet.Type != "message" && packet.Type != "whisper_result") || packet.ReplyTo == "" {
			continue
		}
		if _, cached := m.messageRowsByID[packet.ReplyTo]; cached {
			parents[packet.ReplyTo] = struct{}{}
		}
	}

	rowDelta := 0
	for parentID := range parents {
		delta, ok := m.replaceCachedMessageRows(parentID)
		if !ok {
			m.rebuildMessageCache()
			if oldScroll > 0 {
				m.scroll += len(m.renderedLines) - oldLineCount
			}
			m.clampScroll()
			return
		}
		rowDelta += delta
	}

	for _, packet := range packets {
		rowDelta += m.appendCachedMessageRows(packet)
	}
	if oldScroll > 0 {
		m.scroll += rowDelta
	}
	m.clampScroll()
}

func (m *model) appendCachedMessageRows(packet Packet) int {
	lineCount := m.renderPacketLineCount(packet, m.width)
	start := len(m.renderedLines)
	m.renderedLines = append(m.renderedLines, make([]string, lineCount)...)
	rows := messageRowRange{Start: start, End: start + lineCount}
	m.messageRowRanges = append(m.messageRowRanges, rows)
	if packet.ID != "" && lineCount>0 {
		if m.messageRowsByID == nil {
			m.messageRowsByID = make(map[string]messageRowRange)
		}
		m.messageRowsByID[packet.ID] = rows
	}
	m.renderWindowValid = false
	return lineCount
}

func replaceCachedRows[T any](source []T, start, end int, replacement []T) []T {
	updated := make([]T, 0, len(source)-(end-start)+len(replacement))
	updated = append(updated, source[:start]...)
	updated = append(updated, replacement...)
	updated = append(updated, source[end:]...)
	return updated
}

func (m *model) resizeCachedMessageRows(index, newCount int) int {
	if index < 0 || index >= len(m.messageRowRanges) {
		return 0
	}
	if newCount < 0 {newCount=0}
	oldRows := m.messageRowRanges[index]
	messageID := m.messages[index].ID
	// A message can change its reply markers without changing its height.
	// Its cached body/link hitboxes must still be discarded in that case.
	delete(m.messageBodyRangesByID, messageID)
	delete(m.messageLinkRangesByID, messageID)

	delta := newCount - (oldRows.End - oldRows.Start)
	if delta == 0 {
		clear(m.renderedLines[oldRows.Start:oldRows.End])
		m.renderWindowValid = false
		return 0
	}
	m.renderedLines = replaceCachedRows(m.renderedLines, oldRows.Start, oldRows.End, make([]string, newCount))
	m.messageRowRanges[index] = messageRowRange{Start: oldRows.Start, End: oldRows.Start + newCount}
	for i := index + 1; i < len(m.messageRowRanges); i++ {
		m.messageRowRanges[i].Start += delta
		m.messageRowRanges[i].End += delta
	}
	for id, rows := range m.messageRowsByID {
		if id != messageID && rows.Start >= oldRows.End {
			rows.Start += delta
			rows.End += delta
			m.messageRowsByID[id] = rows
		}
	}
	if messageID!="" && newCount>0 {m.messageRowsByID[messageID] = m.messageRowRanges[index]}else{delete(m.messageRowsByID,messageID)}
	m.renderWindowValid = false
	return delta
}

func (m *model) replaceCachedMessageRows(messageID string) (int, bool) {
	if !m.renderCacheValid || m.renderCacheWidth != m.width {
		return 0, false
	}
	rows, exists := m.messageRowsByID[messageID]
	if !exists || rows.Start < 0 || rows.End > len(m.renderedLines) || rows.End <= rows.Start {
		return 0, false
	}
	index := sort.Search(len(m.messageRowRanges), func(i int) bool {
		return m.messageRowRanges[i].End > rows.Start
	})
	if index >= len(m.messageRowRanges) || m.messages[index].ID != messageID {
		return 0, false
	}
	message, exists := m.messageByID[messageID]
	if !exists {
		return 0, false
	}
	lineCount := m.renderPacketLineCount(message, m.width)
	delta := m.resizeCachedMessageRows(index, lineCount)
	if delta == 0 {
		clear(m.renderedLines[rows.Start:rows.End])
		m.renderWindowValid = false
	}
	return delta, true
}

func (m *model) rebuildMessageCache() {
	m.rebuildMessageIndexes()
	if m.width < 1 {
		m.renderedLines = nil
		m.messageRowsByID = nil
		m.messageRowRanges = nil
		m.messageBodyRangesByID = nil
		m.messageLinkRangesByID = nil
		m.renderWindowValid = false
		m.renderCacheValid = false
		return
	}

	m.messageBodyRangesByID = make(map[string][]messageBodyRange)
	m.messageLinkRangesByID = make(map[string][][]messageLinkRange)
	lines := make([]string, 0, len(m.messages))
	messageRows := make(map[string]messageRowRange, len(m.messages))
	rowRanges := make([]messageRowRange, len(m.messages))
	for index, message := range m.messages {
		start := len(lines)
		lineCount := m.renderPacketLineCount(message, m.width)
		lines = append(lines, make([]string, lineCount)...)
		rows := messageRowRange{Start: start, End: len(lines)}
		rowRanges[index] = rows
		if message.ID != "" && lineCount>0 {
			messageRows[message.ID] = rows
		}
	}
	m.renderedLines = lines
	m.messageRowsByID = messageRows
	m.messageRowRanges = rowRanges
	m.renderCacheWidth = m.width
	m.renderCacheValid = true
	m.renderWindowValid = false
	m.refreshRenderedWindow()
}

// refreshRenderedWindow styles only the visible rows plus a small three-row
// buffer. The row index still spans the full history for accurate scrolling.
func (m *model) refreshRenderedWindow() {
	if !m.renderCacheValid || m.renderCacheWidth != m.width || m.width < 1 {
		return
	}
	total := len(m.renderedLines)
	if total == 0 || len(m.messageRowRanges) == 0 {
		if m.renderWindowValid && m.renderWindowEnd > m.renderWindowStart {
			clear(m.renderedLines[m.renderWindowStart:m.renderWindowEnd])
		}
		m.renderWindowStart, m.renderWindowEnd = 0, 0
		m.renderWindowValid = true
		return
	}

	visibleHeight := max(1, m.messageHeight()-1)
	maxScroll := max(0, total-visibleHeight)
	scroll := min(max(m.scroll, 0), maxScroll)
	visibleStart := max(0, total-visibleHeight-scroll)
	visibleEnd := min(total, visibleStart+visibleHeight)
	requestedStart := max(0, visibleStart-3)
	requestedEnd := min(total, visibleEnd+3)
	first := sort.Search(len(m.messageRowRanges), func(i int) bool {
		return m.messageRowRanges[i].End > requestedStart
	})
	last := sort.Search(len(m.messageRowRanges), func(i int) bool {
		return m.messageRowRanges[i].Start >= requestedEnd
	})
	if first >= last {
		return
	}
	actualStart := m.messageRowRanges[first].Start
	actualEnd := m.messageRowRanges[last-1].End
	oldWindowValid := m.renderWindowValid && m.renderWindowEnd > m.renderWindowStart
	oldStart, oldEnd := m.renderWindowStart, m.renderWindowEnd
	if oldWindowValid && actualStart >= oldStart && actualEnd <= oldEnd {
		return
	}

	// Keep already-styled messages that remain in both windows. Small scroll
	// steps usually move the window by only one or two messages; clearing and
	// redrawing the full visible buffer would needlessly rerender all of them.
	overlapStart, overlapEnd := 0, 0
	if oldWindowValid {
		overlapStart = max(actualStart, oldStart)
		overlapEnd = min(actualEnd, oldEnd)
		if overlapStart >= overlapEnd {
			clear(m.renderedLines[oldStart:oldEnd])
			overlapStart, overlapEnd = 0, 0
		} else {
			if oldStart < overlapStart {
				clear(m.renderedLines[oldStart:overlapStart])
			}
			if overlapEnd < oldEnd {
				clear(m.renderedLines[overlapEnd:oldEnd])
			}
		}
	}

	for index := first; index < last; index++ {
		rows := m.messageRowRanges[index]
		if oldWindowValid && rows.Start >= overlapStart && rows.End <= overlapEnd {
			continue
		}
		rendered := m.renderPacketLines(m.messages[index], m.width)
		expected := rows.End - rows.Start
		if len(rendered) != expected {
			// Correct this message's index if the lightweight counter ever drifts
			// from the renderer, then retry with the updated global row offsets.
			m.resizeCachedMessageRows(index, len(rendered))
			m.refreshRenderedWindow()
			return
		}
		copy(m.renderedLines[rows.Start:rows.End], rendered)
	}
	m.renderWindowStart = actualStart
	m.renderWindowEnd = actualEnd
	m.renderWindowValid = true
}

func (m model) maxScroll() int {
	lines := m.renderMessageLines()

	// One line is permanently reserved for typing.
	visibleHeight := m.messageHeight() - 1

	if visibleHeight < 1 {
		visibleHeight = 1
	}

	max := len(lines) - visibleHeight

	if max < 0 {
		return 0
	}

	return max
}

func (m *model) clampScroll() {
	maxScroll := m.maxScroll()
	if m.scroll < 0 {
		m.scroll = 0
	}
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}
	if m.scroll==0{m.unreadBelow=false;m.unreadFlashGeneration++;m.unreadFlashPhase=0}
	m.refreshRenderedWindow()
	m.refreshMessageHover()
}

func (m model) scrollbarContains(x, y int) bool {
	return !m.cfg.HideScrollbars && x == m.chatScrollbarX() && y >= 2 && y <= 1+m.messageHeight()
}

func (m model) scrollbarThumb() (top, thumbHeight, trackHeight int) {
	return m.scrollbarThumbForLineCount(len(m.renderMessageLines()))
}

func (m model) scrollbarThumbForLineCount(total int) (top, thumbHeight, trackHeight int) {
	visible := max(1, m.messageHeight()-1)
	fromTop := max(0, total-visible)-m.scroll
	return scrollbarGeometry(total, visible, m.messageHeight()-2, fromTop)
}

func (m *model) setScrollFromTrack(trackPosition int) {
	total := len(m.renderMessageLines())
	_, thumbHeight, _ := m.scrollbarThumbForLineCount(total)
	m.setScrollFromThumbTopForLineCount(trackPosition-thumbHeight/2, total)
}

func (m *model) setScrollFromThumbTop(top int) {
	total := len(m.renderMessageLines())
	m.setScrollFromThumbTopForLineCount(top, total)
}

func (m *model) setScrollFromThumbTopForLineCount(top, total int) {
	_, thumbHeight, trackHeight := m.scrollbarThumbForLineCount(total)
	maxTop := trackHeight - thumbHeight
	if maxTop < 0 {
		maxTop = 0
	}
	if top < 0 {
		top = 0
	}
	if top > maxTop {
		top = maxTop
	}
	visible := max(1, m.messageHeight()-1)
	maxScroll := max(0, total-visible)
	if maxTop > 0 {
		m.scroll = maxScroll - scaleScrollbarPosition(top, maxTop, maxScroll)
	} else {
		m.scroll = 0
	}
	m.refreshRenderedWindow()
	m.refreshMessageHover()
}

func (m model) scrollbarHoldCmd(generation int) tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg {
		return scrollbarHoldMsg{generation: generation}
	})
}
