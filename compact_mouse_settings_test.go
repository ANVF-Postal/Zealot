package main

import (
 "testing"
 "strings"
 tea "charm.land/bubbletea/v2"
)

func TestForcedCompactSideBordersAndTimestamps(t *testing.T){
 m:=newMessageInteractionTestModel(80)
 p:=interactionTestPacket("compact-times","hello")
 m.cfg.CompactMode="on"
 m.cfg.HideCompactTimestamps=true
 if !m.sideBordersHidden(80) || m.chatContentWidth(80)!=79 || m.chatScrollbarX()!=79 {t.Fatal("forced compact geometry")}
 if m.timestamp(p.Time)!=""{t.Fatal("compact timestamp not hidden")}
 rows:=m.renderPacketBaseLines(p,80)
 if len(rows)!=1 || len(rows)!=m.renderPacketLineCount(p,80){t.Fatalf("compact timestamp row remained: %v",rows)}
 m.cfg.CompactMode="resize"
 if m.sideBordersHidden(80) || m.chatContentWidth(80)!=77 || m.timestamp(p.Time)==""{t.Fatal("normal layout did not restore")}
 if m.timestamp(p.Time,48)!=""{t.Fatal("resize compact timestamp remains")}
 m.cfg.CompactMode="off"
 if m.timestamp(p.Time,48)==""{t.Fatal("off hides timestamp unexpectedly")}
}

func TestMouseSettingsCanBeRestoredFromKeyboard(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 cfg:=defaultConfig()
 cfg.DisableMouse=true
 m:=newModel(cfg,"default",false,nil)
 m.width,m.height=80,30
 if m.View().MouseMode!=tea.MouseModeNone{t.Fatal("mouse reporting enabled")}
 updated,_:=m.Update(tea.MouseClickMsg{X:0,Y:0,Button:tea.MouseLeft})
 m=updated.(model)
 if m.optionsOpen || m.splashOpen{t.Fatal("disabled click changed panel")}
 updated,_=m.Update(tea.KeyPressMsg{Code:',',Mod:tea.ModCtrl})
 m=updated.(model)
 if !m.optionsOpen{t.Fatal("keyboard Settings shortcut failed")}
 for i:=0;i<4;i++{m.optionsKey("tab")}
 m.optionsKey("enter")
 m.optionsKey("ctrl+s")
 if m.cfg.DisableMouse || m.View().MouseMode==tea.MouseModeNone{t.Fatal("could not restore mouse using keyboard")}
}
func TestNewSettingsHaveConfigComments(t *testing.T){
 for _,key:=range []string{"compact_mode","compact_hide_timestamps","mouse_support","highlight_mentions","chatfx_fps"}{
  if configSettingComment(key)==""{t.Fatalf("missing comment: %s",key)}
  if !strings.Contains(updateConfigValues("",[]configFileEntry{{key:key,value:"true"}}),configSettingComment(key)){t.Fatalf("missing appended comment: %s",key)}
 }
}
