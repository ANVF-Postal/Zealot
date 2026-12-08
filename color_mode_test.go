package main

import (
 "testing"
 tea "charm.land/bubbletea/v2"
 "github.com/charmbracelet/colorprofile"
)

func TestColorModeProfileAndAutoRestore(t *testing.T){
 m:=newModel(defaultConfig(),"default",false,nil)
 original:=m.cfg.Theme
 m.cfg.ColorMode="16"
 updated,cmd:=m.handleColorProfile(tea.ColorProfileMsg{Profile:colorprofile.TrueColor})
 m=updated.(model)
 if cmd==nil || cmd().(tea.ColorProfileMsg).Profile!=colorprofile.ANSI{t.Fatal("forced profile not applied")}
 updated,_=m.handleColorProfile(tea.ColorProfileMsg{Profile:colorprofile.ANSI})
 m=updated.(model)
 if m.terminalColorProfile!=colorprofile.TrueColor{t.Fatal("manual mode replaced auto profile")}
 for _,tc:=range []struct{mode string;profile colorprofile.Profile}{
  {"auto",colorprofile.TrueColor},{"truecolor",colorprofile.TrueColor},{"256",colorprofile.ANSI256},{"16",colorprofile.ANSI},{"monochrome",colorprofile.ASCII},
 }{
  m.cfg.ColorMode=tc.mode
  if got:=m.colorProfileCommand()().(tea.ColorProfileMsg).Profile;got!=tc.profile{t.Fatalf("%s: %v",tc.mode,got)}
 }
 if m.cfg.Theme!=original{t.Fatal("stored palette changed")}
}

func TestColorModePersistenceAndDefaults(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 m:=newModel(defaultConfig(),"default",false,nil)
 m.width,m.height=80,30
 m.connected=false
 m.openOptionsBrowser()
 m.optionsDraft.ColorMode="256"
 m.saveOptions()
 cfg,err:=loadConfig()
 if err!=nil || cfg.ColorMode!="256"{t.Fatalf("persisted mode: %s %v",cfg.ColorMode,err)}
 m.optionsActions()[2].action()
 if normalizeColorMode(m.optionsDraft.ColorMode)!="auto"{t.Fatal("defaults did not restore Auto")}
}

func TestDetectedColorModeReadout(t *testing.T) {
 m:=newModel(defaultConfig(),"default",false,nil)
 if m.detectedColorModeLabel()!="[ DETECTING... ]"{t.Fatal("missing initial detection state")}
 m.terminalColorProfileKnown=true
 m.cfg.ColorMode="16"
 m.openOptionsBrowser()
 m.selectOptionsCategory(4)
 for _,tc:=range []struct{profile colorprofile.Profile;label string}{
  {colorprofile.TrueColor,"[ TRUECOLOR ]"},
  {colorprofile.ANSI256,"[ 256 ]"},
  {colorprofile.ANSI,"[ 16 ]"},
  {colorprofile.ASCII,"[ MONOCHROME ]"},
  {colorprofile.NoTTY,"[ NO TTY ]"},
  {colorprofile.Unknown,"[ UNKNOWN ]"},
 }{
  m.terminalColorProfile=tc.profile
  found:=false
  for i,row:=range m.optionsRows(){
   if row.label!="Detected color mode"{continue}
   found=true
   if i==0 || m.optionsRows()[i-1].label!="Color mode" || row.value!=tc.label || row.change!=nil || row.action!=nil{t.Fatalf("incorrect readout: %s",row.value)}
  }
  if !found{t.Fatal("missing readout")}
 }
}
