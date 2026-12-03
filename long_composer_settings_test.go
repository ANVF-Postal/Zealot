package main

import (
 "strings"
 "testing"
 tea "charm.land/bubbletea/v2"
 "charm.land/lipgloss/v2"
)

func TestMonochromeNamesPreserveStoredIdentity(t *testing.T){
 m:=newMessageInteractionTestModel(80)
 p:=interactionTestPacket("mono","hello")
 m.cfg.MonochromeNames=true
 want:=lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme.AccentColor)).Background(lipgloss.Color(m.cfg.Theme.Background)).Bold(true).Render(p.User.Name)
 if !strings.Contains(strings.Join(m.renderPacketBaseLines(p,80),"\n"),want){t.Fatal("username is not accent colored")}
 if p.User.Color!="#7CFFCB"{t.Fatal("stored username color modified")}
 m.cfg.MonochromeNames=false
 if m.displayUsernameColor(p.User.Color)!=p.User.Color{t.Fatal("original color not restored")}
}

func TestAdaptiveHeightOnlyForLongDraft(t *testing.T){
 cfg:=defaultConfig()
 cfg.AdaptiveHeight=true
 cfg.AdaptOnlyLong=true
 m:=newModel(cfg,"default",false,nil)
 m.width,m.height=80,40
 m.connected=false
 m.resizeInput()
 if m.input.DynamicHeight{t.Fatal("ordinary draft adaptive")}
 m.input.SetValue("/LONG")
 m.input.MoveToEnd()
 updated,_:=m.Update(tea.KeyPressMsg{Code:' ',Text:" "})
 m=updated.(model)
 if !m.input.DynamicHeight{t.Fatal("long draft not adaptive")}
 m.input.SetValue("ordinary")
 m.input.MoveToEnd()
 updated,_=m.Update(tea.KeyPressMsg{Code:'x',Text:"x"})
 m=updated.(model)
 if m.input.DynamicHeight || m.input.Height()!=cfg.InputHeight{t.Fatal("ordinary draft did not collapse")}
 m.input.SetValue("/longer")
 if m.longComposerDraft(){t.Fatal("partial command incorrectly recognized")}
}

func TestLongSendKeyPreference(t *testing.T){
 for _,tc:=range []struct{enabled bool;draft string;shift bool;newline bool}{
  {true,"/long hello",false,true},
  {true,"/long hello",true,false},
  {false,"/long hello",false,false},
  {false,"/long hello",true,true},
  {true,"ordinary",false,false},
  {true,"ordinary",true,true},
 }{
  cfg:=defaultConfig()
  cfg.LongShiftEnterSend=tc.enabled
  m:=newModel(cfg,"default",false,nil)
  m.width,m.height=100,40
  m.connected=false // send path is intentionally a no-op; newline path must edit.
  m.resizeInput()
  m.input.SetValue(tc.draft)
  m.input.MoveToEnd()
  key:=tea.KeyPressMsg{Code:tea.KeyEnter}
  if tc.shift{key.Mod=tea.ModShift}
  updated,_:=m.Update(key)
  m=updated.(model)
  if strings.HasSuffix(m.input.Value(),"\n")!=tc.newline{t.Fatalf("enabled=%v draft=%q mod=%v got %q",tc.enabled,tc.draft,tc.shift,m.input.Value())}
 }
}

func TestLongComposerSettingsPersist(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 m:=newModel(defaultConfig(),"default",false,nil)
 m.width,m.height=80,30
 m.openOptionsBrowser()
 m.optionsDraft.MonochromeNames=true
 m.optionsDraft.AdaptOnlyLong=true
 m.optionsDraft.LongShiftEnterSend=true
 m.saveOptions()
 cfg,err:=loadConfig()
 if err!=nil || !cfg.MonochromeNames || !cfg.AdaptOnlyLong || !cfg.LongShiftEnterSend{t.Fatalf("settings persistence: %+v %v",cfg,err)}
}

func TestComposerEnterUsesPhysicalKeyModifiers(t *testing.T){
 for _,key:=range []tea.KeyPressMsg{
  {Code:tea.KeyEnter,Mod:tea.ModShift,Text:"\r"},
  {Code:tea.KeyEnter,Mod:tea.ModShift,Text:"\n"},
  {Code:tea.KeyKpEnter,Mod:tea.ModShift},
 }{
  if composerKeystroke(key)!="shift+enter"{t.Fatalf("modified enter not recognized: %+v",key)}
  m:=newModel(defaultConfig(),"default",false,nil)
  m.width,m.height=80,30
  m.connected=false
  m.resizeInput()
  m.input.SetValue("/long hello")
  m.input.MoveToEnd()
  updated,_:=m.Update(key)
  if !strings.HasSuffix(updated.(model).input.Value(),"\n"){t.Fatal("modified enter did not insert newline")}
 }
}

func TestDedicatedNewlineShortcut(t *testing.T){
 for _,enabled:=range []bool{false,true}{
  for _,code:=range []rune{'n','j'}{
   cfg:=defaultConfig()
   cfg.LongShiftEnterSend=enabled
   m:=newModel(cfg,"default",false,nil)
   m.width,m.height=80,30
   m.connected=false
   m.resizeInput()
   m.input.SetValue("/long hello")
   m.input.MoveToEnd()
   updated,_:=m.Update(tea.KeyPressMsg{Code:code,Mod:tea.ModCtrl})
   if got:=updated.(model).input.Value();got!="/long hello\n"{t.Fatalf("Ctrl+%c enabled=%v: %q",code,enabled,got)}
  }
 }
}
