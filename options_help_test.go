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
	if m.longReader==nil || m.optionsHelpTitle!="Terminal bell"{t.Fatal("bell help did not open")}
	m.closeLongReader()
	if !m.optionsOpen || m.optionsDraft!=draft || m.optionsHelpTitle!=""{t.Fatal("help close lost settings draft")}
}
