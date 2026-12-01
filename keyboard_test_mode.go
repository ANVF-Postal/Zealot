package main

import (
 "fmt"
 "strings"
 tea "charm.land/bubbletea/v2"
)

// Standalone probe: no chat connection, no file logging, no config writes.
type keyboardProbe struct {
 full bool
 report string
 rows []string
}
func (m keyboardProbe) Init() tea.Cmd{return nil}
func (m keyboardProbe) Update(msg tea.Msg)(tea.Model,tea.Cmd){
 switch k:=msg.(type){
 case tea.KeyboardEnhancementsMsg:
  m.report=fmt.Sprintf("flags=0x%x all-keys=%v associated-text=%v",k.Flags,k.SupportsAllKeysAsEscapeCodes(),k.SupportsAssociatedText())
 case tea.KeyPressMsg:
  switch k.Keystroke(){
  case "ctrl+c","esc":return m,tea.Quit
  case "f2":
   m.full=!m.full
   m.report="waiting for capability report"
   m.rows=append(m.rows,fmt.Sprintf("--- full reporting=%v ---",m.full))
  default:
   m.rows=append(m.rows,fmt.Sprintf("code=%d mod=0x%x text=%q stroke=%q string=%q",k.Code,k.Mod,k.Text,k.Keystroke(),k.String()))
  }
 }
 if len(m.rows)>12{m.rows=m.rows[len(m.rows)-12:]}
 return m,nil
}
func (m keyboardProbe) View() tea.View{
 v:=tea.NewView(fmt.Sprintf("Zealot keyboard test (no chat connection)\nF2: toggle full reporting | Esc/Ctrl+C: quit\nFull reporting: %v | %s\n\nPress Enter, Shift+Enter, Ctrl+Enter, Ctrl+N, Ctrl+J.\n\n%s\n",m.full,m.report,strings.Join(m.rows,"\n")))
 v.AltScreen=true
 v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes=m.full
 v.KeyboardEnhancements.ReportAssociatedText=m.full
 return v
}
func runKeyboardTest() error{
 _,err:=tea.NewProgram(keyboardProbe{report:"no capability report yet"}).Run()
 return err
}
