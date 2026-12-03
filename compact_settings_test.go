package main

import (
 "testing"
 "strings"
)

func TestCompactSettingChangesLayout(t *testing.T){
 m:=newMessageInteractionTestModel(80)
 p:=interactionTestPacket("compact-mode","hello")
 for _,tc:=range []struct{mode string;width int;compact bool}{{"resize",48,true},{"resize",80,false},{"on",80,true},{"off",48,false}}{
  m.cfg.CompactMode=tc.mode
  if m.compactMode(tc.width)!=tc.compact{t.Fatalf("mode %s width %d",tc.mode,tc.width)}
  rows:=m.renderPacketBaseLines(p,tc.width)
  if len(rows)!=m.renderPacketLineCount(p,tc.width){t.Fatalf("mode %s: line count mismatch",tc.mode)}
  if (len(rows)>1)!=tc.compact{t.Fatalf("mode %s: unexpected layout %v",tc.mode,rows)}
 }
}
func TestCompactSettingPersistsAndGroupsSkip(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 m:=newModel(defaultConfig(),"default",false,nil)
 m.width,m.height=80,30
 m.openOptionsBrowser()
 m.optionsKey("down")
 m.optionsKey("down")
 m.optionsKey("down")
 if m.optionsRows()[m.optionsSelected].label!="Splash on startup"{t.Fatal("keyboard did not skip grouping row")}
 for _,row:=range m.optionsRows(){if row.label=="Compact mode"{row.change(1)}}
 m.saveOptions()
 cfg,err:=loadConfig()
 if err!=nil || cfg.compactModeValue()!="on"{t.Fatalf("mode not saved: %v %v",cfg.CompactMode,err)}
 if !strings.Contains(stripANSISequences(m.renderOptionsBrowser()),"Compact mode"){t.Fatal("compact setting not rendered")}
}
