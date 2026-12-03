package main

import (
 "fmt"
 "strings"
 "testing"
)

func TestGeneratedConfigSectionsAndOrder(t *testing.T) {
 contents:=defaultConfigFile()
 expected:=[]string{"# GENERAL","name = ","user_color = ","show_startup_splash = ","random_splash_logo = ","Zealot_logo = ","lines_per_scroll = ","show_keyboard_shortcuts = ","show_scrollbars = ","compact_mode = ","compact_hide_timestamps = ","# CHAT","bell = ","show_timestamps = ","timestamp_12_hour = ","timestamp_offset_minutes = ","highlight_mentions = ","highlight_hovered_messages = ","suppress_rainbow_colors = ","monochrome_names = ","confirm_quit = ","# COMPOSER","input_height = ","adaptive_height = ","height_max_percent = ","adapt_only_long = ","confirm_long_send = ","long_shift_enter_send = ","cursor_blinking = ","# CHATFX","chatfx_enabled = ","pause_fx_in_menus = ","chatfx_suppress_launch_messages = ","chatfx_fps = ","chatfx_blocked = ","# ADVANCED","mouse_support = ","color_mode = ","# THEME","background = ","text_color = ","border_color = ","accent_color = ","hover_text_color = ","muted_text_color = ","mention_background_color = ","selection_background_color = "}
 pos:=0
 for _, token:=range expected {
  i:=strings.Index(contents[pos:],token)
  if i<0{t.Fatalf("missing or out-of-order entry %q",token)}
  pos+=i+len(token)
 }
 for _,entry:=range configFileValues(defaultConfig()){
  if strings.Count("\n"+contents,"\n"+entry.key+" = ")!=1{t.Fatalf("missing or duplicated key %s",entry.key)}
 }
 cfg:=parseConfigData([]byte(contents))
 want:=configFileValues(defaultConfig())
 got:=configFileValues(cfg)
 for i,entry:=range want{if got[i]!=entry{t.Fatalf("default changed: got %+v want %+v",got[i],entry)}}
 comment:=configSettingComment("Zealot_logo")
 if !strings.Contains(comment,fmt.Sprintf("0-%d",len(splashLogos)-1)) || !strings.Contains(comment,fmt.Sprintf("%d available logos",len(splashLogos))){t.Fatalf("incorrect splash range: %q",comment)}
}
