package main

import (
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestReloadConfigurationAppliesExternalEditsWithoutWriting(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 path:=configPath()
 if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{t.Fatal(err)}
 data:=strings.Replace(defaultConfigFile(),"lines_per_scroll = 3","lines_per_scroll = 7",1)
 data=strings.Replace(data,"accent_color = \"#7C5CFC\"","accent_color = \"#FF8800\"",1)
 if err:=os.WriteFile(path,[]byte(data),0600);err!=nil{t.Fatal(err)}
 m:=newModel(defaultConfig(),"default",false,nil)
 m.width,m.height=80,30
 m.connected=false
 m.input.SetValue("draft")
 m.openOptionsBrowser()
 m.reloadOptionsConfig()
 if m.cfg.scrollLines()!=7 || m.cfg.Theme.AccentColor!="#FF8800" || m.optionsDraft!=m.cfg || m.input.Value()!="draft"{t.Fatalf("reload failed: %s",m.optionsStatus)}
 got,err:=os.ReadFile(path)
 if err!=nil || string(got)!=data{t.Fatal("reload rewrote file")}
 m.optionsDraft.LinesPerScroll=9
 m.reloadOptionsConfig()
 if m.optionsDraft.LinesPerScroll!=9 || m.cfg.scrollLines()!=7{t.Fatal("reload discarded unsaved changes")}
 m.optionsDraft=m.cfg
 if err:=os.Remove(path);err!=nil{t.Fatal(err)}
 m.reloadOptionsConfig()
 if m.cfg.scrollLines()!=7 || !strings.HasPrefix(m.optionsStatus,"Reload failed:"){t.Fatal("missing config changed active settings")}
}
