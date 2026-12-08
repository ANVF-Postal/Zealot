package main

import (
 "strings"

 tea "charm.land/bubbletea/v2"
 "github.com/charmbracelet/colorprofile"
)

var colorModes=[]string{"auto","truecolor","256","16","monochrome"}

func normalizeColorMode(value string)string{
 value=strings.ToLower(strings.TrimSpace(value))
 for _,mode:=range colorModes{if value==mode{return mode}}
 return "auto"
}
func nextColorMode(value string,delta int)string{
 value=normalizeColorMode(value)
 for i,mode:=range colorModes{if mode==value{return colorModes[((i+delta)%len(colorModes)+len(colorModes))%len(colorModes)]}}
 return "auto"
}
func colorModeLabel(value string)string{
 switch normalizeColorMode(value){
 case "truecolor":return "[ TRUECOLOR ]"
 case "256":return "[ 256 ]"
 case "16":return "[ 16 ]"
 case "monochrome":return "[ MONOCHROME ]"
 default:return "[ AUTO ]"
 }
}
func (m model) desiredColorProfile()colorprofile.Profile{
 switch normalizeColorMode(m.cfg.ColorMode){
 case "truecolor":return colorprofile.TrueColor
 case "256":return colorprofile.ANSI256
 case "16":return colorprofile.ANSI
 case "monochrome":return colorprofile.ASCII
 default:return m.terminalColorProfile
 }
}
func (m *model) colorProfileCommand()tea.Cmd{
 if !m.terminalColorProfileKnown && normalizeColorMode(m.cfg.ColorMode)=="auto"{return nil}
 profile:=m.desiredColorProfile()
 m.requestedColorProfile=profile
 m.colorProfileRequestPending=true
 return func()tea.Msg{return tea.ColorProfileMsg{Profile:profile}}
}
func (m model) handleColorProfile(msg tea.ColorProfileMsg)(tea.Model,tea.Cmd){
 if m.colorProfileRequestPending && msg.Profile==m.requestedColorProfile{
  m.colorProfileRequestPending=false
  return m,tea.ClearScreen
 }
 // Bubble Tea emits the detected profile at startup and when capabilities
 // change. Preserve that profile so Auto can restore it later.
 m.terminalColorProfile=msg.Profile
 m.terminalColorProfileKnown=true
 if msg.Profile!=m.desiredColorProfile(){return m,m.colorProfileCommand()}
 return m,tea.ClearScreen
}

// detectedColorModeLabel describes the automatic profile, not the override.
func (m model) detectedColorModeLabel() string {
 if !m.terminalColorProfileKnown {return "[ DETECTING... ]"}
 switch m.terminalColorProfile {
 case colorprofile.TrueColor: return colorModeLabel("truecolor")
 case colorprofile.ANSI256: return colorModeLabel("256")
 case colorprofile.ANSI: return colorModeLabel("16")
 case colorprofile.ASCII: return colorModeLabel("monochrome")
 case colorprofile.NoTTY: return "[ NO TTY ]"
 default: return "[ UNKNOWN ]"
 }
}
