package main

import "testing"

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
