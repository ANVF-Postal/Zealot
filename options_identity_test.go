package main

import "testing"

func TestSettingsIdentityDraftPreservesComposer(t *testing.T){
	t.Setenv("XDG_CONFIG_HOME",t.TempDir())
	m:=newModel(defaultConfig(),"default",false,nil)
	m.width,m.height=80,30
	m.input.SetValue("unfinished chat")
	m.openOptionsBrowser()
	m.beginOptionsEdit("Username")
	m.input.SetValue("NewName")
	m.finishOptionsEdit()
	if m.optionsDraft.Name!="NewName" || m.cfg.Name=="NewName" || m.input.Value()!="unfinished chat"{t.Fatal("username staging or composer restoration failed")}
	m.beginOptionsEdit("Color")
	m.input.SetValue("aabbcc")
	m.finishOptionsEdit()
	if m.optionsDraft.UserColor!="#AABBCC"{t.Fatal("color normalization failed")}
	m.saveOptions()
	cfg,err:=loadConfig()
	if err!=nil || cfg.Name!="NewName" || cfg.UserColor!="#AABBCC"{t.Fatalf("identity persistence: %+v %v",cfg,err)}
}
