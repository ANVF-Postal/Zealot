package main

import (
	"fmt"
	"image/color"
	"os"
	"strconv"
	"strings"
	"time"
	tea "charm.land/bubbletea/v2"

	"charm.land/lipgloss/v2"
)

var optionsCategories = []string{"General", "Chat", "Composer", "ChatFX", "Advanced"}

type optionsRow struct {
	label string
	value string
	change func(int)
	action func()
}

func (m model) splashOptionsButtonContains(x, y int) bool {
	if !m.splashOpen || m.themesOpen || m.commandsOpen || m.optionsOpen {
		return false
	}
	button := "[SETTINGS]"
	left := m.themeBrowserContentStartX()
	start := left + max(0, (m.chatContentWidth(m.width)-lipgloss.Width(button))/2)
	return y == 2+len(m.splashRows())-1-m.splashScroll &&
		y >= 2 && y < 2+m.messageHeight() && x >= start && x < start+lipgloss.Width(button)
}

func (m *model) openOptionsBrowser() {
	m.optionsOpen = true
	m.splashOpen = true
	m.usersOpen = false
	m.optionsCategory, m.optionsSelected, m.optionsScroll = 0, 0, 0
	m.optionsRowSelected=false
	m.optionsCategoryScroll=0
	m.closeOptionsHelp()
	m.optionsDraft = m.cfg
	m.optionsDraft.FXDisabled=m.fxDisabled
	m.optionsDraft.FXFPS=m.fxRenderFPS
	if m.optionsDraft.FXFPS<1 {m.optionsDraft.FXFPS=chatFXDefaultFPS}
	m.optionsStatus = ""
}

func (m *model) closeOptionsBrowser() {
	if m.optionsEditField!="" {m.cancelOptionsEdit();return}
	if m.optionsDraft != m.cfg && m.optionsStatus != "Unsaved changes. Esc again to discard." {
		m.optionsStatus = "Unsaved changes. Esc again to discard."
		return
	}
	m.stopOptionsRails()
	m.optionsOpen = false
	m.optionsDividerDragging=false
	m.optionsCategoryDragging=false
	m.optionsStatus = ""
	m.clampSplashScroll()
}

func optionsToggle(v bool) string {
	if v { return "[ ON ]" }
	return "[ OFF ]"
}

func (m *model) optionsRows() []optionsRow {
	d := &m.optionsDraft
	var rows []optionsRow
	switch m.optionsCategory {
	case 0:
		rows = []optionsRow{
			{label:"Username", value:d.Name,action:func(){m.beginOptionsEdit("Username")}},
			{label:"Color", value:d.UserColor,action:func(){m.beginOptionsEdit("Color")}},
			{},
			{label:"Splash on startup",value:optionsToggle(d.ShowStartupSplash),change:func(_ int){d.ShowStartupSplash=!d.ShowStartupSplash}},
			{label:"Random splash logo",value:optionsToggle(!d.FixedSplashLogo),change:func(_ int){d.FixedSplashLogo=!d.FixedSplashLogo;if d.FixedSplashLogo{d.ZealotLogo=m.splashLogoIndex}}},
			{},
			{label:"Lines per scroll",value:fmt.Sprintf("[-] %d [+]",d.scrollLines()),change:func(n int){d.LinesPerScroll=min(99,max(1,d.scrollLines()+n))}},
			{},
			{label:"Show keyboard shortcuts",value:optionsToggle(!d.HideKeyboardShortcuts),change:func(_ int){d.HideKeyboardShortcuts=!d.HideKeyboardShortcuts}},
			{label:"Show scrollbars",value:optionsToggle(!d.HideScrollbars),change:func(_ int){d.HideScrollbars=!d.HideScrollbars}},
			{},
			{label:"Compact mode",value:optionsCompactLabel(*d),change:func(n int){modes:=[]string{"on","off","resize"};i:=2;for j,v:=range modes{if v==d.compactModeValue(){i=j}};d.CompactMode=modes[(i+n+3)%3]}},
			{label:"Hide compact timestamps",value:optionsToggle(d.HideCompactTimestamps),change:func(_ int){d.HideCompactTimestamps=!d.HideCompactTimestamps}},
		}
	case 1:
		format:="24-hour";if d.TwelveHourTime{format="12-hour"}
		sign:="+";offset:=d.TimeOffsetMinutes;if offset<0{sign="-";offset=-offset}
		rows=[]optionsRow{
			{label:"Terminal bell",value:optionsBellLabel(*d),change:func(n int){mode:=0;if d.Bell{mode=1};if d.BellMention{mode=2};mode=(mode+n+3)%3;d.Bell=mode!=0;d.BellMention=mode==2}},
			{},
			{label:"Show timestamps",value:optionsToggle(!d.HideTimestamps),change:func(_ int){d.HideTimestamps=!d.HideTimestamps}},
			{label:"Timestamp format",value:"[ "+format+" ]",change:func(_ int){d.TwelveHourTime=!d.TwelveHourTime}},
			{label:"Offset hours",value:fmt.Sprintf("[-] %s%02d [+]",sign,offset/60),change:func(n int){d.TimeOffsetMinutes=min(1439,max(-1439,d.TimeOffsetMinutes+n*60))}},
			{label:"Offset minutes",value:fmt.Sprintf("[-] %s%02d [+]",sign,offset%60),change:func(n int){d.TimeOffsetMinutes=min(1439,max(-1439,d.TimeOffsetMinutes+n))}},
			{},
			{label:"Highlight mentions",value:optionsToggle(!d.DisableMentionHighlight),change:func(_ int){d.DisableMentionHighlight=!d.DisableMentionHighlight}},
			{label:"Highlight hovered messages",value:optionsToggle(!d.DisableHoverHighlight),change:func(_ int){d.DisableHoverHighlight=!d.DisableHoverHighlight}},
			{},
			{label:"Suppress rainbow colors",value:optionsToggle(d.SuppressRainbow),change:func(_ int){d.SuppressRainbow=!d.SuppressRainbow}},
			{label:"Monochrome names",value:optionsToggle(d.MonochromeNames),change:func(_ int){d.MonochromeNames=!d.MonochromeNames}},
			{},
			{label:"Confirm Quit click",value:optionsToggle(!d.QuitWithoutConfirm),change:func(_ int){d.QuitWithoutConfirm=!d.QuitWithoutConfirm}},
		}
	case 2:
		rows = []optionsRow{
			{label:"Input height", value:fmt.Sprintf("[-] %d [+]",d.InputHeight), change:func(n int){d.InputHeight = min(8,max(1,d.InputHeight+n))}},
			{label:"Adaptive height", value:optionsToggle(d.AdaptiveHeight), change:func(_ int){d.AdaptiveHeight = !d.AdaptiveHeight}},
			{label:"Maximum height (%)", value:fmt.Sprintf("[-] %d [+]",d.HeightMaxPercent), change:func(n int){if d.AdaptiveHeight {d.HeightMaxPercent=min(100,max(1,d.HeightMaxPercent+n))}}},
			{label:"Only adapt for /long",value:optionsToggle(d.AdaptOnlyLong),change:func(_ int){d.AdaptOnlyLong=!d.AdaptOnlyLong}},
			{},
			{label:"Confirm sending /long",value:optionsToggle(d.ConfirmLongSend),change:func(_ int){d.ConfirmLongSend=!d.ConfirmLongSend}},
			{label:"/long Shift + Enter send",value:optionsToggle(d.LongShiftEnterSend),change:func(_ int){d.LongShiftEnterSend=!d.LongShiftEnterSend}},
			{},
			{label:"Cursor blinking",value:optionsToggle(!d.DisableCursorBlink),change:func(_ int){d.DisableCursorBlink=!d.DisableCursorBlink}},
		}
	case 3:
		rows = []optionsRow{{label:"Enable ChatFX",value:optionsToggle(!d.FXDisabled),change:func(_ int){d.FXDisabled=!d.FXDisabled}},{label:"Pause effects in menus",value:optionsToggle(!d.KeepFXRunningInMenus),change:func(_ int){d.KeepFXRunningInMenus=!d.KeepFXRunningInMenus}},{label:"Suppress launch messages",value:optionsToggle(d.FXSuppressLaunchMessages),change:func(_ int){d.FXSuppressLaunchMessages=!d.FXSuppressLaunchMessages}},{label:"Animation FPS",value:fmt.Sprintf("[-] %d [+]",d.FXFPS),change:func(n int){d.FXFPS=min(chatFXMaxFPS,max(1,d.FXFPS+n))}}}
		for _,name:=range optionsEffects {bit:=optionsEffectBit(name);value:="[x]";if d.FXBlocked&bit!=0{value="[ ]"};rows=append(rows,optionsRow{label:name,value:value,change:func(_ int){d.FXBlocked^=bit}})}
	case 4:
		rows = []optionsRow{{label:"Mouse support",value:optionsToggle(!d.DisableMouse),change:func(_ int){d.DisableMouse=!d.DisableMouse}},{},{label:"Color mode",value:colorModeLabel(d.ColorMode),change:func(n int){d.ColorMode=nextColorMode(d.ColorMode,n)}},{label:"Detected color mode",value:m.detectedColorModeLabel()},{},{label:"Configuration path", value:configPath()},{label:"Reload configuration",value:"[Reload]",action:m.reloadOptionsConfig}}
	}
	return rows
}

func (m *model) optionsActions() []optionsRow {
	d := &m.optionsDraft
	return []optionsRow{{label:"[Save]",action:m.saveOptions},optionsRow{label:"[Cancel]",action:func(){m.optionsDraft=m.cfg;m.closeOptionsBrowser()}},optionsRow{label:"[Defaults]",action:func(){
		defaults:=defaultConfig()
		d.Bell=defaults.Bell
		d.BellMention=false
		d.HideTimestamps=false
		d.TwelveHourTime=false
		d.TimeOffsetMinutes=0
		d.DisableMentionHighlight=false
		d.MonochromeNames=false
		d.QuitWithoutConfirm=false
		d.ShowStartupSplash=defaults.ShowStartupSplash
		d.FixedSplashLogo=false
		d.ZealotLogo=defaults.ZealotLogo
		d.LinesPerScroll=defaults.LinesPerScroll
		d.CompactMode=defaults.CompactMode
		d.HideCompactTimestamps=false
		d.DisableMouse=false
		d.SuppressRainbow=false
		d.DisableHoverHighlight=false
		d.ConfirmLongSend=false
		d.DisableCursorBlink=false
		d.HideKeyboardShortcuts=false
		d.HideScrollbars=false
		d.ColorMode=defaults.ColorMode
		d.KeepFXRunningInMenus=false
		d.FXDisabled=false
		d.FXSuppressLaunchMessages=false
		d.FXFPS=chatFXDefaultFPS
		d.FXBlocked=0
		d.InputHeight=defaults.InputHeight
		d.AdaptiveHeight=defaults.AdaptiveHeight
		d.AdaptOnlyLong=false
		d.LongShiftEnterSend=false
		d.HeightMaxPercent=defaults.HeightMaxPercent
		m.optionsStatus="Defaults staged; save to apply."
	}}}
}

func (m *model) saveOptions() {
	m.optionsStatus=""
	d:=m.optionsDraft
	var entries []configFileEntry
	old:=configFileValues(m.cfg)
	for i,entry:=range configFileValues(d){if entry.value!=old[i].value || (entry.key=="Zealot_logo" && d.FixedSplashLogo && !m.cfg.FixedSplashLogo){entries=append(entries,entry)}}
	if len(entries)>0 {if err:=saveConfigValues(entries);err!=nil{m.optionsStatus="Save failed: "+err.Error();return}}
	m.applyOptionsConfig(d)
	if m.optionsStatus=="" {m.optionsStatus="Saved."}
}

func (m *model) applyOptionsConfig(d Config){
	oldConfig:=m.cfg
	m.cfg=d
	if d.DisableCursorBlink{styles:=m.input.Styles();styles.Cursor.Blink=false;m.input.SetStyles(styles)}
	if oldConfig.Theme!=d.Theme{m.refreshThemeStyles()}
	m.applyOptionsIdentity(oldConfig)
	if d.FixedSplashLogo{m.splashLogoIndex=d.ZealotLogo}
	m.fxDisabled=d.FXDisabled
	m.fxRenderFPS=d.FXFPS
	m.fxFading=nil
	m.fxTickGeneration++
	m.fxTickPending=false
	if !m.terminalEnabled(){m.terminalClearReveals()}
	m.resizeInput()
	if m.longReader!=nil{m.prepareLongReader()}
	m.commandsRowsCache=nil
	m.clampUsersScroll()
	m.clampThemeDetailsScroll()
	m.rebuildMessageCache()
	m.clampScroll()
	m.clampSplashScroll()
	m.optionsDraft=m.cfg
	m.clampOptionsScroll()
}

// The menu keeps one title, one setting and the action row even on short screens.
func (m model) optionsHeaderRows() int {
	if m.messageHeight()<9{return 1}
	return 2
}
func (m model) optionsHintRows() int {
	if m.messageHeight()-m.optionsHeaderRows()<3{return 0}
	return 1
}
func (m model) optionsVisibleRows() int { return max(0,m.messageHeight()-m.optionsHeaderRows()-m.optionsHintRows()-1) }
func (m model) optionsFirstY() int{return 2+m.optionsHeaderRows()}
func (m model) optionsCategoryVisibleRows() int{return max(0,m.messageHeight()-m.optionsHeaderRows())}
func (m model) maxOptionsCategoryScroll() int{return max(0,len(optionsCategories)-m.optionsCategoryVisibleRows())}
func (m model) optionsColumnWidths()(int,int){
	columns:=max(1,m.chatInnerWidth(m.width)-1)
	left:=m.optionsLeftWidth
	if left<=0{left=themeBrowserLeftWidth(columns)}
	lo,hi:=themeBrowserLeftBounds(columns)
	left=min(max(left,lo),hi)
	return left,max(1,columns-left)
}
func (m *model) setOptionsDivider(x int){
	columns:=max(1,m.chatInnerWidth(m.width)-1)
	lo,hi:=themeBrowserLeftBounds(columns)
	m.optionsLeftWidth=min(max(x-m.themeBrowserContentStartX(),lo),hi)
	m.clampOptionsScroll()
}
func (m *model) scrollOptionsCategories(delta int){
	m.optionsCategoryScroll=min(max(0,m.optionsCategoryScroll+delta),m.maxOptionsCategoryScroll())
}
func (m *model) revealOptionsCategory(){
	visible:=m.optionsCategoryVisibleRows()
	if m.optionsCategory<m.optionsCategoryScroll{m.optionsCategoryScroll=m.optionsCategory}
	if visible>0 && m.optionsCategory>=m.optionsCategoryScroll+visible{m.optionsCategoryScroll=m.optionsCategory-visible+1}
	m.scrollOptionsCategories(0)
}
func (m model) optionsCategoryWheelContains(x,y int)bool{
	left,_:=m.optionsColumnWidths()
	x-=m.themeBrowserContentStartX()
	return x>=0 && x<left && y>=m.optionsFirstY() && y<m.optionsFirstY()+m.optionsCategoryVisibleRows()
}
func (m model) optionsCategoryThumb()(int,int,int){
	visible:=m.optionsCategoryVisibleRows()
	return scrollbarGeometry(len(optionsCategories),visible,visible,m.optionsCategoryScroll)
}
func (m *model) setOptionsCategoryThumb(top int){
	_,thumb,track:=m.optionsCategoryThumb()
	m.optionsCategoryScroll=scrollbarScrollForThumb(top,len(optionsCategories),m.optionsCategoryVisibleRows(),track,thumb)
	m.scrollOptionsCategories(0)
}

func (m model) maxOptionsScroll() int {
	return max(0,len(m.optionsRows())-m.optionsVisibleRows())
}

func (m *model) clampOptionsScroll() {
	m.scrollOptionsCategories(0)
	m.optionsScroll=min(max(0,m.optionsScroll),m.maxOptionsScroll())
	m.optionsHelpScroll=min(max(0,m.optionsHelpScroll),m.maxOptionsHelpScroll())
}

func (m *model) selectOptionsCategory(n int) {
	m.stopOptionsRails()
	m.optionsCategory=min(len(optionsCategories)-1,max(0,n))
	m.revealOptionsCategory()
	m.optionsSelected,m.optionsScroll=0,0
	m.optionsRowSelected=false
	m.closeOptionsHelp()
	m.optionsStatus=""
}

func (m *model) optionsKey(key string) {
	if m.optionsHelpTitle!="" {
		switch key {
		case "esc","escape","f1":m.closeOptionsHelp()
		case "up":m.scrollOptions(-1)
		case "down":m.scrollOptions(1)
		case "pgup":m.scrollOptions(-m.optionsHelpVisibleRows())
		case "pgdown":m.scrollOptions(m.optionsHelpVisibleRows())
		case "ctrl+home":m.optionsHelpScroll=0
		case "ctrl+end":m.optionsHelpScroll=m.maxOptionsHelpScroll()
		case "tab":m.selectOptionsCategory((m.optionsCategory+1)%len(optionsCategories))
		case "shift+tab":m.selectOptionsCategory((m.optionsCategory+len(optionsCategories)-1)%len(optionsCategories))
		}
		return
	}
	if key=="esc" || key=="escape" {m.closeOptionsBrowser();return}
	m.optionsStatus=""
	rows:=append(m.optionsRows(),m.optionsActions()...)
	switch key {
	case "tab": m.selectOptionsCategory((m.optionsCategory+1)%len(optionsCategories));return
	case "shift+tab": m.selectOptionsCategory((m.optionsCategory+len(optionsCategories)-1)%len(optionsCategories));return
	case "up": if !m.optionsRowSelected {m.optionsSelected=0}else{m.optionsSelected=max(0,m.optionsSelected-1)};m.optionsRowSelected=true
	case "down": if !m.optionsRowSelected {m.optionsSelected=0}else{m.optionsSelected=min(len(rows)-1,m.optionsSelected+1)};m.optionsRowSelected=true
	case "pgup": m.optionsSelected=max(0,m.optionsSelected-m.optionsVisibleRows());m.optionsRowSelected=true
	case "pgdown": m.optionsSelected=min(len(rows)-1,m.optionsSelected+m.optionsVisibleRows());m.optionsRowSelected=true
	case "ctrl+s": m.saveOptions();return
	case "f1": m.openOptionsHelp(m.optionsSelected);return
	case "left","right","enter","space":
		if rows[m.optionsSelected].label==""{return}
		m.optionsRowSelected=true
		row:=rows[m.optionsSelected]
		if row.action!=nil && (key=="enter" || key=="space"){row.action();return}
		if row.change!=nil {delta:=1;if key=="left"{delta=-1};row.change(delta)}
	default:return
	}
	// Blank grouping rows occupy physical space but are not selectable.
	if rows[m.optionsSelected].label==""{
		delta:=1
		if key=="up" || key=="pgup"{delta=-1}
		for m.optionsSelected>=0 && m.optionsSelected<len(rows) && rows[m.optionsSelected].label==""{m.optionsSelected+=delta}
		m.optionsSelected=min(len(rows)-1,max(0,m.optionsSelected))
	}
	visible:=m.optionsVisibleRows()
	if m.optionsSelected>=len(m.optionsRows()) {return}
	if m.optionsSelected<m.optionsScroll {m.optionsScroll=m.optionsSelected}
	if m.optionsSelected>=m.optionsScroll+visible {m.optionsScroll=m.optionsSelected-visible+1}
	m.clampOptionsScroll()
}

func (m *model) optionsClick(x,y int) {
	if m.optionsEditField!=""{return}
	if y==0 {if x<lipgloss.Width("ZEALOT") || x>=m.width-lipgloss.Width("[X]"){if m.optionsHelpTitle!=""{m.closeOptionsHelp()}else{m.closeOptionsBrowser()}};return}
	left,right:=m.optionsColumnWidths()
	x-=m.themeBrowserContentStartX()
	first:=m.optionsFirstY()
	if x<0{return}
	if x==left && y>=2 && y<2+m.messageHeight(){
		m.optionsDividerDragging=true
		return
	}
	if x<left {
		if y<first || y>=first+m.optionsCategoryVisibleRows(){return}
		if !m.cfg.HideScrollbars && x==left-1 {
			m.clickOptionsRail(1,y-first)
			return
		}
		if index:=y-first+m.optionsCategoryScroll; index>=0 && index<len(optionsCategories){m.selectOptionsCategory(index)}
		return
	}
	if x<=left || x>left+right || y<2{return}
	if m.optionsHelpTitle!=""{
		if y>=first && y<first+m.optionsHelpVisibleRows(){
			if !m.cfg.HideScrollbars && x==left+right{m.clickOptionsRail(2,y-first);return}
			m.clickOptionsHelpChoice(x-left-1,y-first)
		}
		return
	}
	rows:=m.optionsRows()
	if y==1+m.messageHeight() {
		for i,a:=range m.optionsActions(){start:=optionsActionStart(i); if x-left-1>=start && x-left-1<start+lipgloss.Width(a.label){a.action();return}}
		return
	}
	if y<first || y>=first+m.optionsVisibleRows(){return}
	m.clampOptionsScroll()
	if !m.cfg.HideScrollbars && x==left+right {
		m.clickOptionsRail(2,y-first)
		return
	}
	i:=y-first+m.optionsScroll
	if i<0 || i>=len(rows) || rows[i].label==""{return}
	m.optionsSelected=i
	m.optionsRowSelected=true
	m.optionsStatus=""
	row:=rows[i]
	_,value,start:=optionsRowLayout(row,max(0,right-m.scrollbarColumns()))
	pos:=x-left-1
	if value!=row.value || pos<start || pos>=start+lipgloss.Width(value){return}
	if row.action!=nil {row.action();return}
	if row.change!=nil {
		if strings.HasPrefix(value,"[-]") {
			if pos<start+3 {row.change(-1)} else if pos>=start+lipgloss.Width(value)-3 {row.change(1)}
		} else {row.change(1)}
	}
}

// The renderer and mouse hitboxes share the same cell geometry.
func optionsRowLayout(row optionsRow,width int)(label,value string,start int){
	// truncateANSI deliberately clamps its width to at least one cell.
	// An exhausted label budget must instead produce no visible label,
	// otherwise the value spills into the scrollbar and clipping loses its background.
	if width>1 {value=truncateANSI(row.value,width-1)}
	start=max(0,width-lipgloss.Width(value))
	if start>1 {label=truncateANSI(row.label,start-1)}
	return
}

func optionsActionStart(i int) int {return []int{0,7,16}[i]}

func (m model) renderOptionsBrowser() string {
	left,right:=m.optionsColumnWidths()
	height:=max(1,m.messageHeight())
	bg:=lipgloss.Color(m.cfg.Theme.Background)
	accent:=lipgloss.Color(m.cfg.Theme.AccentColor)
	border:=lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.BorderColor)).Background(bg)
	normal:=lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.TextColor)).Background(bg)
	selected:=lipgloss.NewStyle().Foreground(bg).Background(accent)
	l:=[]string{m.styles.accent.Render("SETTINGS")}
	if m.optionsHeaderRows()==2{l=append(l,border.Render(strings.Repeat("─",left)))}
	categoryVisible:=m.optionsCategoryVisibleRows()
	for j:=0;j<categoryVisible;j++{
		i:=j+min(m.optionsCategoryScroll,m.maxOptionsCategoryScroll())
		line:=""
		style:=normal
		if i<len(optionsCategories){
			label:=optionsCategories[i]
			if i==m.optionsCategory{style=selected;line="› "+label}else{line="  "+label}
		}
		glyph:=m.optionsRailGlyph(1,j)
		l=append(l,fitThemeRowWithBackground(style.Render(line),max(0,left-m.scrollbarColumns()),bg)+m.renderScrollbarGlyph(border,glyph))
	}
	l=fitThemeRows(l,height,left,bg)
	status:=""
	if m.optionsDraft!=m.cfg {status="Unsaved • Ctrl+S"}
	if m.optionsStatus!="" {status=m.optionsStatus}
	if m.optionsStatus=="" && m.optionsRowSelected {if rows:=m.optionsRows();m.optionsSelected>=0 && m.optionsSelected<len(rows){status=optionsHelp(rows[m.optionsSelected].label).short;if m.optionsDraft!=m.cfg{status+=" • Unsaved"}}}
	r:=[]string{m.styles.accent.Render(optionsCategories[m.optionsCategory])}
	if m.optionsHeaderRows()==2{r=append(r,border.Render(strings.Repeat("─",right)))}
	rows:=m.optionsRows()
	visible:=m.optionsVisibleRows()
	scroll:=min(max(0,m.optionsScroll),m.maxOptionsScroll())
	for j:=0;j<visible && j+m.optionsHeaderRows()<height;j++ {
		i:=scroll+j
		line:=""
		if i<len(rows){
			row:=rows[i]
			width:=max(0,right-m.scrollbarColumns())
			label,value,start:=optionsRowLayout(row,width)
			style:=normal
			if m.optionsRowSelected && i==m.optionsSelected {style=style.Background(lipgloss.Color(m.cfg.Theme.MentionBackgroundColor))}
			valueStyle:=optionsValueStyle(style,accent,m.cfg.Theme.MutedTextColor,row.value)
			if row.label=="Color" && validUserColor(row.value){valueStyle=style.Foreground(lipgloss.Color(row.value))}
			if row.label=="Color mode" || row.label=="Detected color mode"{valueStyle=style.Foreground(accent).Bold(true)}
			line=style.Render(label+strings.Repeat(" ",max(0,start-lipgloss.Width(label))))+valueStyle.Render(value)
		}
		glyph:=m.optionsRailGlyph(2,j)
		r=append(r,fitThemeRowWithBackground(line,max(0,right-m.scrollbarColumns()),bg)+m.renderScrollbarGlyph(border,glyph))
	}
	if height>=2 {
		r=fitThemeRows(r,height-1-m.optionsHintRows(),right,bg)
		if m.optionsHintRows()>0{r=append(r,normal.Render(status))}
		buttons:=""
		for i,a:=range m.optionsActions(){if i>0 {buttons+=normal.Render(" ")};if m.optionsRowSelected && m.optionsSelected==len(rows)+i{buttons+=selected.Render(a.label)}else{buttons+=m.styles.accent.Render(a.label)}}
		r=append(r,buttons)
	}
	if m.optionsHelpTitle!="" {r=m.renderOptionsHelpRows(right,height)}
	r=fitThemeRows(r,height,right,bg)
	div:=make([]string,height)
	for i:=range div{div[i]=border.Render("│")}
	content:=lipgloss.JoinHorizontal(lipgloss.Top,strings.Join(l,"\n"),strings.Join(div,"\n"),strings.Join(r,"\n"))
	return m.chatBorderStyle().Width(m.width).Height(m.messageHeight()).Render(content)
}

var optionsEffects=[]string{"rain","snow","blizzard","embers","fire","matrix","confetti","fireworks","static","glitch","interrogation","bubbles","aquarium","terminal"}
func optionsEffectBit(name string) uint16 {
	for i,v:=range optionsEffects{if v==name{return 1<<i}}
	return 0
}
func optionsBlockedEffects(mask uint16) string {
	var names []string
	for _,name:=range optionsEffects{if mask&optionsEffectBit(name)!=0{names=append(names,name)}}
	return strings.Join(names,",")
}
func optionsBellValue(c Config) string {
	if c.BellMention{return strconv.Quote("mention")}
	return strconv.FormatBool(c.Bell)
}
func optionsBellLabel(c Config) string {
	if c.BellMention{return "[ MENTION ]"}
	return optionsToggle(c.Bell)
}
func (m model) shouldRingBell(p Packet) bool {
	if !m.cfg.Bell || strings.EqualFold(p.User.Name,m.user.Name){return false}
	if !m.cfg.BellMention{return p.Type=="message"}
	if p.Type=="whisper_result" && strings.EqualFold(p.WhisperTo,m.user.Name){return true}
	if p.Type!="message"{return false}
	for _,name:=range p.Mentions{if strings.EqualFold(name,m.user.Name){return true}}
	if p.ReplyTo!=""{for _,parent:=range m.messages{if parent.ID==p.ReplyTo && strings.EqualFold(parent.User.Name,m.user.Name){return true}}}
	return false
}

func optionsValueStyle(normal lipgloss.Style, accent color.Color, muted string,value string) lipgloss.Style {
	switch value {
	case "[ ON ]","[ MENTION ]","[x]":return normal.Foreground(accent).Bold(true)
	case "[ OFF ]","[ ]":return normal.Foreground(lipgloss.Color(muted))
	default:return normal
	}
}

type settingHelp struct {short,detail string}

func optionsHelp(label string) settingHelp {
	switch label {
	case "Username": return settingHelp{"Your display name.","Click the value to edit your username in the composer. Enter stages the new name; Save requests the change from the server. Names must be 1–32 characters with no whitespace."}
	case "Color": return settingHelp{"Your username color.","Click the value to edit your username color. Enter accepts six hexadecimal digits or an ANSI color index (0–255). Save applies the color to your identity."}
	case "Terminal bell": return settingHelp{"Control notification sounds.","Choose which incoming messages trigger your terminal's audible notification.\n\nOn: Ring for incoming chat messages.\n\nOff: Do not ring the bell.\n\nMention: Ring for direct mentions, received whispers and replies to your messages."}
	case "Splash on startup": return settingHelp{"Open the splash screen at launch.","Choose which screen Zealot opens when you connect.\n\nOn: Open the splash screen.\n\nOff: Open the chat directly."}
	case "Random splash logo": return settingHelp{"Rotate splash artwork.","Choose whether the splash artwork changes or stays fixed.\n\nOn: Rotate the logo when opening the splash screen or clicking the artwork.\n\nOff: Save the currently displayed logo and restore it on subsequent launches."}
	case "Lines per scroll": return settingHelp{"Mousewheel rows per notch (1–99).","Sets how many lines a mousewheel event moves in chat and all scrollable menus and readers. One provides fine control; larger values move faster. Keyboard and scrollbar controls are unchanged. Save to apply."}
	case "Show timestamps": return settingHelp{"Show message times.","Control the visibility of message times in your local chat display. Server timestamps are unchanged.\n\nOn: Display timestamps, subject to the compact timestamp preference.\n\nOff: Hide timestamps in all chat layouts."}
	case "Timestamp format": return settingHelp{"Choose 12 or 24-hour time.","Choose how local message times are displayed.\n\n12-hour: Show hours and minutes with AM or PM.\n\n24-hour: Show hours and minutes using the 24-hour clock."}
	case "Offset hours": return settingHelp{"Adjust displayed time by hours.","Adds a signed manual offset to the client-local timestamp. Zero keeps the operating system's local time."}
	case "Offset minutes": return settingHelp{"Fine-tune the time offset.","Adjust the same signed offset in one-minute steps. Hours and minutes together determine the displayed adjustment."}
	case "Monochrome names": return settingHelp{"Display names using the theme accent.","Choose how usernames are colored on your client. Other users continue to see the original colors.\n\nOn: Use your theme's accent color for usernames.\n\nOff: Use each user's own color."}
	case "Only adapt for /long": return settingHelp{"Grow the composer only for /long.","Restrict adaptive composer height to long-message drafts. This setting requires Adaptive height to be enabled.\n\nOn: Only /long drafts can expand. Ordinary drafts retain the configured input height.\n\nOff: All drafts can expand within the configured maximum height."}
	case "/long Shift + Enter send": return settingHelp{"Use Enter for paragraphs in /long.","Choose how to write paragraphs and send long messages. This only changes /long drafts. Ctrl+N always inserts a newline (Ctrl+J also works), and clicking Send still sends.\n\nOn: Enter inserts a newline. Shift+Enter sends the message.\n\nOff: Enter sends the message. Shift+Enter inserts a newline."}
	case "Highlight mentions": return settingHelp{"Highlight the background of mentions.","Control the background of messages mentioning you. Inline @username colors and notification bells are unaffected.\n\nOn: Use the theme's mention highlight background.\n\nOff: Use the normal chat background."}
	case "Hide compact timestamps": return settingHelp{"Hide times in compact mode only.","Control timestamp visibility specifically in compact chat layout. The global Show timestamps setting takes precedence.\n\nOn: Hide timestamps while compact mode is active.\n\nOff: Keep timestamps visible in compact mode when Show timestamps is enabled."}
	case "Detected color mode":return settingHelp{"The terminal profile used by Auto.","Shows the automatically detected terminal color profile, even when a manual color mode is selected. This readout is informational and cannot be changed directly.\n\nIf the detected profile differs from your expectations, check TERM, COLORTERM and your terminal configuration."}
	case "Color mode":return settingHelp{"Choose the terminal color profile.","Override automatic terminal color detection without changing your stored theme or username colors. Save applies the selected output profile immediately.\n\nAuto: Use the detected terminal profile.\n\nTruecolor: Use full 24-bit RGB colors.\n\n256: Reduce colors to the terminal 256-color palette.\n\n16: Reduce colors to the basic 16-color palette.\n\nMonochrome: Use the terminal default foreground and background, retaining text attributes."}
	case "Mouse support": return settingHelp{"Enable terminal mouse input.","Control terminal mouse reporting. To recover without a mouse, press Ctrl+, to open Settings, Tab to Advanced, then Enter to toggle Mouse support and Ctrl+S to save.\n\nOn: Enable clicks, scrolling, dragging, selection and hover.\n\nOff: Disable mouse input. Keyboard shortcuts remain available."}
	case "Compact mode": return settingHelp{"Choose when compact chat layout is used.","Choose when Zealot uses its space-saving chat layout, including short reply badges, compact whispers and poll results.\n\nOn: Always use compact formatting and remove side borders.\n\nOff: Prefer normal formatting. Extremely narrow windows may still require a compact fallback.\n\nResize: Automatically use compact formatting at 48 columns or below; side borders disappear at 49 columns."}
	case "Confirm Quit click": return settingHelp{"Require a second Quit click.","Choose whether clicking the footer's Quit button requires confirmation. Keyboard quit shortcuts are unaffected.\n\nOn: Require a second click to quit.\n\nOff: Quit immediately when clicked."}
	case "Input height": return settingHelp{"Minimum composer rows (1–8).","Sets the minimum number of visible text rows in the message composer, subject to available terminal space."}
	case "Adaptive height": return settingHelp{"Grow the composer while typing.","Control whether the message composer grows as you type. Growth is limited by the maximum height and available terminal space.\n\nOn: Allow the composer to expand, subject to Only adapt for /long.\n\nOff: Keep the configured input height, shrinking if necessary to preserve chat space."}
	case "Maximum height (%)": return settingHelp{"Limit adaptive composer height.","Sets the maximum percentage of terminal height available to the adaptive composer. Has no effect when adaptive height is off."}
	case "Suppress launch messages":return settingHelp{"Hide ChatFX launch notices.","Controls whether ChatFX launch announcements appear in your local chat history. Effects themselves, stop notices and other system messages are unaffected.\n\nOn: Hide launch notices, including local effects.\n\nOff: Show all retained launch notices, including those previously hidden."}
	case "Suppress rainbow colors":return settingHelp{"Display rainbow messages in normal text colors.","Display rainbow messages in normal text colors.\n\nOn: Suppress rainbow coloring locally.\n\nOff: Display rainbow messages as sent."}
	case "Highlight hovered messages":return settingHelp{"Control pointer-driven message highlighting.","Control pointer-driven message highlighting.\n\nOn: Highlight messages under the mouse.\n\nOff: Keep ordinary message colors while hovering; links and clicks still work."}
	case "Confirm sending /long":return settingHelp{"Require confirmation when clicking Send for a long message.","Require confirmation when clicking Send for a long message.\n\nOn: The Send button becomes [Sure?] until clicked again.\n\nOff: Clicking Send sends immediately. Keyboard sending is unchanged."}
	case "Cursor blinking":return settingHelp{"Control the composer cursor animation.","Control the composer cursor animation.\n\nOn: Blink while editing text.\n\nOff: Keep the cursor static."}
	case "Show scrollbars":return settingHelp{"Show or hide scrollbars.","Control scrollbar visibility across chat and menus.\n\nOn: Display scrollbars and enable their mouse controls.\n\nOff: Reclaim their columns for content. Wheel and keyboard scrolling still work."}
	case "Show keyboard shortcuts":return settingHelp{"Control the footer containing keyboard hints and clickable controls.","Control the footer containing keyboard hints and clickable controls.\n\nOn: Show the footer when space permits.\n\nOff: Hide the footer and reclaim one row. Keyboard shortcuts still work."}
	case "Pause effects in menus":return settingHelp{"Control background ChatFX simulation while a menu is open. Effect durations continue to elapse.","Control background ChatFX simulation while a menu is open. Effect durations continue to elapse.\n\nOn: Pause unseen particle simulation to save resources.\n\nOff: Continue simulation behind menus."}
	case "Enable ChatFX": return settingHelp{"Enable local visual effects.","Control visual effects on your client. Other users' preferences are unaffected.\n\nOn: Display locally allowed ChatFX effects.\n\nOff: Disable local ChatFX animations."}
	case "Animation FPS": return settingHelp{"Set animation frame rate (1–60).","Adjusts the target rendering frame rate. Lower rates can reduce terminal redraw load; some effects have their own scheduling behavior."}
	case "Reload configuration":return settingHelp{"Read external configuration changes.","Reload the TOML file from disk and apply its current values immediately, including theme and identity. Unsaved Settings edits must be saved or discarded first. The file is not rewritten; the chat connection and composer draft are preserved."}
	case "Configuration path": return settingHelp{"Location of your TOML file.","Shows the path to the configuration file used by this client. Settings are persisted there when saved."}
	default:
		if optionsEffectBit(label)!=0{return settingHelp{"Allow this effect locally.","Choose whether "+label+" is displayed locally. Other users and the room effect are unaffected.\n\nOn: Allow this effect to render.\n\nOff: Filter this effect locally."}}
		return settingHelp{}
	}
}

func (m *model) openOptionsHelp(index int) {
	rows:=m.optionsRows()
	if index<0 || index>=len(rows) || rows[index].label==""{return}
	m.optionsSelected=index
	m.optionsRowSelected=true
	label:=rows[index].label
	help:=optionsHelp(label)
	if help.detail==""{return}
	m.optionsHelpTitle=label
	m.optionsHelpScroll=0
}

func (m *model) optionsRightClick(x,y int) {
	left,right:=m.optionsColumnWidths()
	x-=m.themeBrowserContentStartX()
	if m.optionsEditField!=""{return}
	first:=m.optionsFirstY()
	if !m.cfg.HideScrollbars {
		pane:=0
		if x==left-1{pane=1}else if x==left+right{pane=2}
		if pane!=0 {
			_,visible,_:=m.optionsRailData(pane)
			if y==first{m.setOptionsRailScroll(pane,0);return}
			if visible>1 && y==first+visible-1{total,_,_:=m.optionsRailData(pane);m.setOptionsRailScroll(pane,total-visible);return}
			return
		}
	}
	if x<=left || x>left+right{return}
	if m.optionsHelpTitle!="" {if y>=2 && y<2+m.messageHeight(){m.closeOptionsHelp()};return}
	if (!m.cfg.HideScrollbars && x==left+right) || y<m.optionsFirstY() || y>=m.optionsFirstY()+m.optionsVisibleRows(){return}
	m.clampOptionsScroll()
	m.openOptionsHelp(y-m.optionsFirstY()+m.optionsScroll)
}

func (m *model) closeOptionsHelp(){
	m.stopOptionsRails()
	m.optionsHelpTitle=""
	m.optionsHelpScroll=0
}

func (m model) optionsHelpVisibleRows() int {return max(0,m.messageHeight()-m.optionsHeaderRows())}

func (m model) optionsHelpLines() []string {
	_,right:=m.optionsColumnWidths()
	var lines []string
	for _,paragraph:=range strings.Split(optionsHelp(m.optionsHelpTitle).detail,"\n"){
		if paragraph==""{lines=append(lines,"");continue}
		lines=append(lines,wrapText(paragraph,max(1,right-m.scrollbarColumns()))...)
	}
	return lines
}

func (m model) maxOptionsHelpScroll() int {
	return max(0,len(m.optionsHelpLines())-m.optionsHelpVisibleRows())
}

func (m *model) scrollOptions(delta int){
	if m.optionsHelpTitle!=""{m.optionsHelpScroll=min(max(0,m.optionsHelpScroll+delta),m.maxOptionsHelpScroll());return}
	m.clampOptionsScroll()
	m.optionsScroll+=delta
	m.clampOptionsScroll()
}

func (m model) renderOptionsHelpRows(width,height int) []string {
	bg:=lipgloss.Color(m.cfg.Theme.Background)
	border:=lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.BorderColor)).Background(bg)
	normal:=lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.TextColor)).Background(bg)
	rows:=[]string{m.styles.accent.Render(m.optionsHelpTitle)}
	if m.optionsHeaderRows()==2{rows=append(rows,border.Render(strings.Repeat("─",width)))}
	lines:=m.optionsHelpLines()
	visible:=m.optionsHelpVisibleRows()
	scroll:=min(max(0,m.optionsHelpScroll),m.maxOptionsHelpScroll())
	for j:=0;j<visible && j+m.optionsHeaderRows()<height;j++{
		line:=""
		if i:=j+scroll;i<len(lines){line=m.renderOptionsHelpLine(lines[i],normal)}
		glyph:=m.optionsRailGlyph(2,j)
		rows=append(rows,fitThemeRowWithBackground(line,max(0,width-m.scrollbarColumns()),bg)+m.renderScrollbarGlyph(border,glyph))
	}
	return rows
}

 // Only the scrollable right pane owns Settings wheel events.
func (m model) optionsWheelContains(x,y int) bool {
	left,right:=m.optionsColumnWidths()
	x-=m.themeBrowserContentStartX()
	if x<=left || x>left+right{return false}
	visible:=m.optionsVisibleRows()
	if m.optionsHelpTitle!=""{visible=m.optionsHelpVisibleRows()}
	return y>=m.optionsFirstY() && y<m.optionsFirstY()+visible
}

func (m *model) beginOptionsEdit(field string){
	if m.optionsEditField!=""{return}
	m.themeComposerBackup=m.input.Value()
	m.optionsEditField=field
	value:=m.optionsDraft.Name
	if field=="Color"{value=m.optionsDraft.UserColor}
	m.input.Placeholder="Edit "+field+" · Enter confirms"
	m.input.SetValue(value)
	m.input.Focus()
	m.optionsStatus="Editing "+field+" · Enter confirms · Esc cancels"
}

func (m *model) cancelOptionsEdit(){
	m.restoreThemeComposer()
	m.optionsEditField=""
	m.optionsStatus=""
}

func (m *model) finishOptionsEdit(){
	value:=strings.TrimSpace(m.input.Value())
	switch m.optionsEditField{
	case "Username":
		if value=="" || len([]rune(value))>32 || len(strings.Fields(value))!=1 || terminalSafeText(value)!=value{m.optionsStatus="Username: 1–32 characters, no whitespace.";return}
		m.optionsDraft.Name=value
	case "Color":
		normalized,ok:=normalizeUserColor(value)
		if !ok{m.optionsStatus="Use #RRGGBB or ANSI color 0–255.";return}
		m.optionsDraft.UserColor=normalized
	default:return
	}
	m.cancelOptionsEdit()
}

func (m *model) applyOptionsIdentity(old Config){
	if old.Name==m.cfg.Name && old.UserColor==m.cfg.UserColor{return}
	if m.client==nil || !m.connected{return}
	if m.isTyping{m.isTyping=false;m.typingGeneration++;m.sendTyping(false)}
	if old.Name!=m.cfg.Name{
		if err:=m.client.send(Packet{Type:"rename",Room:m.room,User:User{Name:m.cfg.Name,Color:m.user.Color}});err!=nil{m.optionsStatus="Saved locally; rename failed: "+err.Error()}
	}
	if old.UserColor!=m.cfg.UserColor{
		if err:=m.client.send(Packet{Type:"color",Room:m.room,User:User{Name:m.user.Name,Color:m.cfg.UserColor}});err!=nil{m.optionsStatus="Saved locally; color change failed: "+err.Error()}else{m.user.Color=m.cfg.UserColor}
	}
}

func optionsCompactLabel(c Config) string {
	switch c.compactModeValue(){case "on":return "[ ON ]";case "off":return "[ OFF ]";default:return "[ RESIZE ]"}
}

 // Style only the choice name, preserving the normal description and colon.
func (m model) renderOptionsHelpLine(line string,normal lipgloss.Style) string {
	for _,name:=range []string{"On","Off","Mention","Resize","12-hour","24-hour","Auto","Truecolor","256","16","Monochrome"}{
		if strings.HasPrefix(line,name+":"){
			return normal.Foreground(lipgloss.Color(m.cfg.Theme.AccentColor)).Render(name)+normal.Render(line[len(name):])
		}
	}
	return normal.Render(line)
}

func (m *model) reloadOptionsConfig(){
	m.optionsStatus=""
	// Runtime FX commands may differ from saved preferences; opening Settings
	// mirrors them into the draft. Do not mistake those for unsaved row edits.
	baseline:=m.cfg
	baseline.FXDisabled=m.fxDisabled
	baseline.FXFPS=m.fxRenderFPS
	if baseline.FXFPS<1{baseline.FXFPS=chatFXDefaultFPS}
	if m.optionsDraft!=m.cfg && m.optionsDraft!=baseline{
		m.optionsStatus="Save or discard unsaved changes before reloading."
		return
	}
	data,err:=os.ReadFile(configPath())
	if err!=nil{m.optionsStatus="Reload failed: "+err.Error();return}
	d:=parseConfigData(data)
	for _,entry:=range themeConfigFileValues(d.Theme){
		value,err:=strconv.Unquote(entry.value)
		if err!=nil || !validUserColor(value){m.optionsStatus="Reload failed: invalid "+entry.key;return}
	}
	if !validUserColor(d.UserColor){m.optionsStatus="Reload failed: invalid user_color";return}
	if len([]rune(d.Name))>32 || len(strings.Fields(d.Name))!=1 || terminalSafeText(d.Name)!=d.Name{m.optionsStatus="Reload failed: invalid username";return}
	m.applyOptionsConfig(d)
	if m.optionsStatus==""{m.optionsStatus="Configuration reloaded."}
}

// Both panes share the same arrow/track geometry. At one row there is only
// room for a track; wheel and keyboard navigation remain available.
func (m model) optionsRailData(pane int)(total,visible,scroll int){
 if pane==1{return len(optionsCategories),m.optionsCategoryVisibleRows(),m.optionsCategoryScroll}
 if m.optionsHelpTitle!=""{return len(m.optionsHelpLines()),m.optionsHelpVisibleRows(),m.optionsHelpScroll}
 return len(m.optionsRows()),m.optionsVisibleRows(),m.optionsScroll
}
func (m model) optionsRailGlyph(pane,pos int)string{
 total,visible,scroll:=m.optionsRailData(pane)
 if visible>=2{
  if pos==0{return "^"}
  if pos==visible-1{return "v"}
 }
 if visible<=2{return "│"}
 top,thumb,_:=scrollbarGeometry(total,visible,visible-2,scroll)
 if total>visible && pos-1>=top && pos-1<top+thumb{return "█"}
 return "│"
}
func (m *model) setOptionsRailScroll(pane,scroll int){
 total,visible,_:=m.optionsRailData(pane)
 scroll=min(max(0,scroll),max(0,total-visible))
 if pane==1{m.optionsCategoryScroll=scroll}else if m.optionsHelpTitle!=""{m.optionsHelpScroll=scroll}else{m.optionsScroll=scroll}
}
func (m *model) scrollOptionsRail(pane,delta int){
 _,_,scroll:=m.optionsRailData(pane)
 m.setOptionsRailScroll(pane,scroll+delta)
}
func (m *model) clickOptionsRail(pane,pos int){
 total,visible,scroll:=m.optionsRailData(pane)
 if total<=visible || visible<2{return}
 if pos==0 || pos==visible-1{
  direction:=1;if pos==0{direction=-1}
  m.scrollOptionsRail(pane,direction*3)
  m.optionsRailHoldPane=pane
  m.optionsRailHoldDirection=direction
  m.optionsRailHoldGeneration++
  return
 }
 top,thumb,track:=scrollbarGeometry(total,visible,visible-2,scroll)
 pos--
 if pos>=top && pos<top+thumb{
  m.optionsRailDragging=pane;m.optionsRailDragOffset=pos-top
 }else{m.setOptionsRailScroll(pane,scrollbarScrollForThumb(pos-thumb/2,total,visible,track,thumb))}
}
func (m *model) dragOptionsRail(y int){
 pane:=m.optionsRailDragging
 total,visible,scroll:=m.optionsRailData(pane)
 _,thumb,track:=scrollbarGeometry(total,visible,visible-2,scroll)
 m.setOptionsRailScroll(pane,scrollbarScrollForThumb(y-m.optionsFirstY()-1-m.optionsRailDragOffset,total,visible,track,thumb))
}
type optionsRailHoldMsg struct{generation int}
func optionsRailHoldCmd(g int)tea.Cmd{return tea.Tick(120*time.Millisecond,func(time.Time)tea.Msg{return optionsRailHoldMsg{g}})}
func (m *model) stopOptionsRails(){
 m.optionsRailDragging=0
 m.optionsRailHoldDirection=0
 m.optionsRailHoldGeneration++
}

// Use the existing row change functions rather than a second mapping of
// setting fields. Only named choices advertised by expanded help are accepted.
func (m *model) clickOptionsHelpChoice(x,y int){
 lines:=m.optionsHelpLines()
 i:=y+m.optionsHelpScroll
 if i<0 || i>=len(lines){return}
 name,_,ok:=strings.Cut(lines[i],":")
 if !ok || x<0 || x>=lipgloss.Width(name){return}
 switch name{case "On","Off","Mention","Resize","12-hour","24-hour","Auto","Truecolor","256","16","Monochrome":default:return}
 target:=strings.ToUpper(name)
 if optionsEffectBit(m.optionsHelpTitle)!=0{
  if name=="On"{target="X"}else if name=="Off"{target=""}else{return}
 }
 // The displayed value is authoritative. Cycle at most five times, with
 // rollback if a choice does not belong to this particular setting.
 before:=m.optionsDraft
 for n:=0;n<5;n++{
  found:=false
  for _,row:=range m.optionsRows(){
   if row.label!=m.optionsHelpTitle || row.change==nil{continue}
   found=true
   current:=strings.ToUpper(strings.Trim(strings.TrimSpace(row.value),"[] "))
   if current==target{
    m.closeOptionsHelp()
    m.optionsStatus="Choice selected; save to apply."
    return
   }
   row.change(1)
   break
  }
  if !found{break}
 }
 // The fifth change may be the target on a five-way setting, but the
 // original value was already checked; restore on any unmatched choice.
 m.optionsDraft=before
}
