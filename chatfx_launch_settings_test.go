package main

import (
 "strings"
 "testing"
)

func TestSuppressLaunchMessagesRetainsHistoryAndGeometry(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 m:=newModel(defaultConfig(),"default",false,nil)
 m.width,m.height=80,30
 m.connected=false
 m.openOptionsBrowser()
 m.optionsDraft.FXSuppressLaunchMessages=true
 m.saveOptions()
 launch:=Packet{ID:"launch",Type:"system",Text:formatChatFXLaunch("Daniel","fireworks",10),FXLaunchNotice:true}
 legacy:=Packet{ID:"legacy",Type:"system",Text:formatChatFXLaunch("Daniel","terminal",0)}
 normal:=interactionTestPacket("normal","Daniel launched fireworks!")
 stop:=Packet{ID:"stop",Type:"system",Text:"Daniel stopped the room effects."}
 m.appendMessages([]Packet{launch,legacy,normal,stop})
 if len(m.messages)!=4{t.Fatal("history discarded")}
 if m.messageRowRanges[0].End!=0 || m.messageRowRanges[1].End!=0{t.Fatal("hidden notices consumed rows")}
 p,_,ok:=m.messageAtRow(0)
 if !ok || p.ID!=normal.ID{t.Fatalf("row lookup: %+v",p)}
 m.chatFXCommand("/rain",[]string{"/rain","self"})
 if m.currentChatFX().name!="rain"{t.Fatal("effect suppressed")}
 if m.messageRowRanges[4].Start!=m.messageRowRanges[4].End{t.Fatal("local launch visible")}
 m.optionsDraft.FXSuppressLaunchMessages=false
 m.saveOptions()
 lines:=stripANSISequences(strings.Join(m.renderAllMessageLines(),"\n"))
 for _,want:=range []string{"Daniel launched fireworks! (10s)","Daniel launched terminal!","You launched rain! (local)","Daniel stopped the room effects."}{
  if !strings.Contains(lines,want){t.Fatalf("missing restored notice %q: %s",want,lines)}
 }
 cfg,err:=loadConfig()
 if err!=nil || cfg.FXSuppressLaunchMessages{t.Fatalf("preference not persisted: %v",err)}
}

func TestLegacyLaunchNoticeMatching(t *testing.T){
 for _,name:=range optionsEffects{
  if !isChatFXLaunchNotice(Packet{Type:"system",Text:formatChatFXLaunch("Someone",name,10)}){t.Fatalf("not recognized: %s",name)}
 }
 for _,p:=range []Packet{
  {Type:"message",Text:"Daniel launched rain!"},
  {Type:"system",Text:"Daniel launched something!"},
  {Type:"system",Text:"Daniel launched rain! extra"},
  {Type:"system",Text:"Daniel stopped the room effects."},
 }{if isChatFXLaunchNotice(p){t.Fatalf("incorrectly suppressed: %+v",p)}}
}
