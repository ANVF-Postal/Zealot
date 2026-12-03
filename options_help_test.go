package main

import (
 "charm.land/lipgloss/v2"
 "testing"
 "strings"
 tea "charm.land/bubbletea/v2"
)

func TestSettingsFixedSplashLogoPersists(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME",t.TempDir())
	m:=newModel(defaultConfig(),"default",false,nil)
	m.width,m.height=80,30
	m.splashLogoIndex=3
	m.openOptionsBrowser()
	for _,row:=range m.optionsRows(){if row.label=="Random splash logo"{row.change(1)}}
	m.saveOptions()
	cfg,err:=loadConfig()
	if err!=nil{t.Fatal(err)}
	if !cfg.FixedSplashLogo || cfg.ZealotLogo!=3{t.Fatalf("fixed logo not saved: %+v",cfg)}
	restarted:=newModel(cfg,"default",false,nil)
	restarted.cycleSplashLogo()
	if restarted.splashLogoIndex!=3{t.Fatal("fixed logo changed")}
}

func TestSettingsHelpKeepsDraft(t *testing.T) {
	m:=newModel(defaultConfig(),"default",false,nil)
	m.width,m.height=80,30
	m.openOptionsBrowser()
	m.selectOptionsCategory(1)
	m.optionsKey("right")
	draft:=m.optionsDraft
	m.openOptionsHelp(0)
	if m.longReader!=nil || m.optionsHelpTitle!="Terminal bell"{t.Fatal("bell help did not open")}
	m.closeOptionsHelp()
	if !m.optionsOpen || m.optionsDraft!=draft || m.optionsHelpTitle!=""{t.Fatal("help close lost settings draft")}
}

func TestSettingsLabelSelectsWithoutChangingAndControlChanges(t *testing.T) {
	m:=newModel(defaultConfig(),"default",false,nil)
	m.width,m.height=80,30
	m.openOptionsBrowser()
	m.selectOptionsCategory(2)
	left,right:=m.themeBrowserColumnWidths()
	start:=m.themeBrowserContentStartX()+left+1
	before:=m.optionsDraft
	m.optionsClick(start,4)
	if !m.optionsRowSelected || m.optionsSelected!=0 || m.optionsDraft!=before{t.Fatal("label click did not select without editing")}
	m.optionsClick(start+right-2,4)
	if m.optionsDraft.InputHeight!=before.InputHeight+1{t.Fatal("plus control did not increment")}
	m.optionsRightClick(start,4)
	if m.optionsHelpTitle!="Input height" || m.longReader!=nil{t.Fatal("help did not stay in settings")}
	m.optionsRightClick(start,4)
	if m.optionsHelpTitle!=""{t.Fatal("right click did not close help")}
}

func TestSettingsScrollSingleRow(t *testing.T) {
	m:=newModel(defaultConfig(),"default",false,nil)
	m.width,m.height=80,15
	m.openOptionsBrowser()
	m.selectOptionsCategory(3)
	m.scrollOptions(1)
	if m.optionsScroll!=1{t.Fatalf("scroll = %d, want 1",m.optionsScroll)}
	m.scrollOptions(-1)
	if m.optionsScroll!=0{t.Fatal("scroll did not return to top")}
}

func TestSettingsWheelMovesRenderedContentExactlyOneRow(t *testing.T) {
	cfg:=defaultConfig()
	cfg.LinesPerScroll=1
	m:=newModel(cfg,"default",false,nil)
	m.width,m.height=80,16
	m.openOptionsBrowser()
	m.selectOptionsCategory(3)
	left,_:=m.themeBrowserColumnWidths()
	x:=m.themeBrowserContentStartX()+left+2
	rows:=m.optionsRows()
	limit:=m.maxOptionsScroll()
	if limit<3{t.Fatal("test needs overflowing settings")}
	for offset:=0;offset<=limit;offset++{
		if m.optionsScroll!=offset{t.Fatalf("wheel offset %d, want %d",m.optionsScroll,offset)}
		// Verify the first rendered setting, not just the scrollbar thumb.
		lines:=strings.Split(stripANSISequences(m.renderOptionsBrowser()),"\n")
		if len(lines)<4 || !strings.Contains(lines[3],rows[offset].label){t.Fatalf("offset %d: first row is not %q: %v",offset,rows[offset].label,lines)}
		next,_:=m.Update(tea.MouseWheelMsg{X:x,Y:4,Button:tea.MouseWheelDown})
		m=next.(model)
	}
	if m.optionsScroll!=limit{t.Fatal("wheel exceeded bottom")}
	for offset:=limit;offset>0;offset--{
		next,_:=m.Update(tea.MouseWheelMsg{X:x,Y:4,Button:tea.MouseWheelUp})
		m=next.(model)
		if m.optionsScroll!=offset-1{t.Fatalf("up wheel offset %d, want %d",m.optionsScroll,offset-1)}
	}
}

func TestLinesPerScrollPersistsAndClamps(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME",t.TempDir())
	m:=newModel(defaultConfig(),"default",false,nil)
	m.width,m.height=80,30
	m.openOptionsBrowser()
	for _,row:=range m.optionsRows(){if row.label=="Lines per scroll"{row.change(96);row.change(1)}}
	if m.optionsDraft.LinesPerScroll!=99 || m.cfg.scrollLines()!=3 {t.Fatal("scroll setting was not staged or clamped")}
	m.saveOptions()
	cfg,err:=loadConfig()
	if err!=nil || cfg.scrollLines()!=99{t.Fatalf("scroll preference not persisted: %v",err)}
	for _,row:=range m.optionsRows(){if row.label=="Lines per scroll"{row.change(-100)}}
	if m.optionsDraft.LinesPerScroll!=1{t.Fatal("scroll preference below minimum")}
}

func TestSettingsWheelUsesConfiguredStep(t *testing.T) {
	cfg:=defaultConfig()
	cfg.LinesPerScroll=4
	m:=newModel(cfg,"default",false,nil)
	m.width,m.height=80,15
	m.openOptionsBrowser()
	m.selectOptionsCategory(3)
	left,_:=m.themeBrowserColumnWidths()
	x:=m.themeBrowserContentStartX()+left+2
	next,_:=m.Update(tea.MouseWheelMsg{X:x,Y:4,Button:tea.MouseWheelDown})
	m=next.(model)
	if m.optionsScroll!=min(4,m.maxOptionsScroll()){t.Fatalf("configured step: got %d",m.optionsScroll)}
	next,_=m.Update(tea.MouseWheelMsg{X:x,Y:4,Button:tea.MouseWheelUp})
	if next.(model).optionsScroll!=0{t.Fatal("wheel up did not reverse configured step")}
}

func TestExpandedSettingsHelpSeparatesModes(t *testing.T){
 m:=newModel(defaultConfig(),"default",false,nil)
 m.width,m.height=100,30
 m.optionsHelpTitle="Compact mode"
 lines:=m.optionsHelpLines()
 for _,prefix:=range []string{"On:","Off:","Resize:"}{
  found:=false
  for i,line:=range lines{
   if strings.HasPrefix(line,prefix){found=true;if i==0 || lines[i-1]!=""{t.Fatalf("mode %s missing preceding blank row",prefix)}}
  }
  if !found{t.Fatalf("mode %s missing from help: %v",prefix,lines)}
 }
}

func TestExpandedHelpOnlyAccentsChoiceName(t *testing.T){
 m:=newModel(defaultConfig(),"default",false,nil)
 normal:=lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.TextColor)).Background(lipgloss.Color(m.cfg.Theme.Background))
 line:=m.renderOptionsHelpLine("On: Enable the setting.",normal)
 want:=normal.Foreground(lipgloss.Color(m.cfg.Theme.AccentColor)).Render("On")+normal.Render(": Enable the setting.")
 if line!=want{t.Fatalf("choice style: %q want %q",line,want)}
}

func TestOptionsRowLayoutExhaustedLabelBudget(t *testing.T){
 row:=optionsRow{label:"Adaptive height",value:"[ OFF ]"}
 for width:=0;width<=20;width++{
  label,value,start:=optionsRowLayout(row,width)
  if start<lipgloss.Width(label) || start+lipgloss.Width(value)>width{t.Fatalf("width %d: label=%q value=%q start=%d",width,label,value,start)}
  if start<=1 && label!=""{t.Fatalf("width %d: exhausted label budget produced %q",width,label)}
 }
}

func TestHelpChoiceDirectColorMode(t *testing.T){
 m:=newModel(defaultConfig(),"default",false,nil)
 m.width,m.height=100,40
 m.openOptionsBrowser()
 m.selectOptionsCategory(4)
 m.optionsDraft.ColorMode="truecolor"
 for i,row:=range m.optionsRows(){if row.label=="Color mode"{m.openOptionsHelp(i)}}
 for i,line:=range m.optionsHelpLines(){if strings.HasPrefix(line,"Auto:"){m.clickOptionsHelpChoice(0,i);break}}
 if normalizeColorMode(m.optionsDraft.ColorMode)!="auto" || m.optionsHelpTitle!=""{t.Fatal("direct choice failed")}
 if normalizeColorMode(m.cfg.ColorMode)!="auto"{t.Fatal("draft committed prematurely")}
}

func TestSettingsRailsAndCompactThreshold(t *testing.T){
 m:=newModel(defaultConfig(),"default",false,nil)
 m.width,m.height=80,15
 m.openOptionsBrowser()
 if m.optionsHeaderRows()!=1{t.Fatal("short menu retained divider")}
 m.height=16
 if m.optionsHeaderRows()!=2{t.Fatal("tall menu removed divider")}
 m.selectOptionsCategory(3)
 visible:=m.optionsVisibleRows()
 if m.optionsRailGlyph(2,0)!="^" || m.optionsRailGlyph(2,visible-1)!="v"{t.Fatal("missing arrows")}
 m.clickOptionsRail(2,visible-1)
 if m.optionsScroll==0{t.Fatal("down arrow did not scroll")}
 m.stopOptionsRails()
}
