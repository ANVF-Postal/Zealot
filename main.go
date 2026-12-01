package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/pprof"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// printZealotError uses the same configured accent as the ZEALOT header.
func printZealotError(cfg Config, err error) {
	prefix := lipgloss.NewStyle().
		Foreground(lipgloss.Color(cfg.Theme.AccentColor)).
		Render("Zealot:")
	fmt.Fprintln(os.Stderr, prefix, err)
}

// -----------------------------------------------------------------------------
// Program entry
// -----------------------------------------------------------------------------

func main() {
	wheelLog := flag.String("debug-wheel", "", "write decoded mousewheel events to a diagnostic file")

	cpuProfile := flag.String(
		"cpuprofile",
		"",
		"write a CPU profile to this file while the interactive chat is running",
	)

	addHistory := flag.Bool(
		"add-history",
		false,
		"enable in-memory history for a new room (must match an existing room)",
	)

	roomFlag := flag.String(
		"room",
		"",
		"room to join",
	)

	flag.Parse()

	if os.Getenv("ZEALOT_INTERNAL_DAEMON") == "1" {
		if err := runServer(); err != nil {
			os.Exit(1)
		}
		return
	}

	room := cleanRoom(*roomFlag)

	if room == "" {
		room = "lobby"
	}

	cfg, err := loadConfig()

	if err != nil {
		fmt.Fprintln(
			os.Stderr,
			"could not load config:",
			err,
		)

		os.Exit(1)
	}

	user := User{
		Name:  cfg.Name,
		Color: cfg.UserColor,
	}

	stdinInfo, statErr := os.Stdin.Stat()
	if statErr == nil && stdinInfo.Mode()&os.ModeCharDevice == 0 {
		// A pipe or redirected file means this is a one-shot letter send rather
		// than an interactive TUI session.
		data, readErr := os.ReadFile("/dev/stdin")
		if readErr != nil {
			fmt.Fprintln(os.Stderr, "could not read letter from stdin:", readErr)
			os.Exit(1)
		}
		if strings.TrimSpace(string(data)) == "" {
			return
		}
		client, connectErr := connectToServer(room, user, *addHistory, true)
		if connectErr != nil {
			printZealotError(cfg, connectErr)
			os.Exit(1)
		}
		sendErr := client.send(Packet{Type: "letter", Room: room, Text: string(data)})
		if sendErr == nil {
			// Wait for the daemon to confirm it handled the letter. This also
			// detects a daemon process that was started from an older binary.
			_ = client.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			acked := false
			for !acked {
				var response Packet
				if decodeErr := client.decoder.Decode(&response); decodeErr != nil {
					sendErr = fmt.Errorf("no delivery confirmation from the Zealot daemon; it may still be running an older version. Restart the daemon and try again")
					break
				}
				if response.Type == "letter_ack" {
					acked = true
				}
			}
		}
		_ = client.conn.Close()
		if sendErr != nil {
			fmt.Fprintln(os.Stderr, "could not send letter:", sendErr)
			os.Exit(1)
		}
		return
	}

	client, err := connectToServer(
		room,
		user,
		*addHistory,
		false,
	)

	if err != nil {
		printZealotError(cfg, err)
		os.Exit(1)
	}

	defer client.conn.Close()

	m := newModel(
		cfg,
		room,
		*roomFlag != "",
		client,
	)

	var wheelFile *os.File
	if *wheelLog != "" {
		wheelFile, err = os.OpenFile(*wheelLog, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {fmt.Fprintln(os.Stderr, "could not open wheel log:", err);os.Exit(1)}
		defer wheelFile.Close()
	}
	motionFilter := mouseMotionFilter{state: m.mouseMotion}
	if wheelFile != nil {motionFilter.wheelLog = wheelFile}
	program := tea.NewProgram(m, tea.WithFilter(motionFilter.filter))

	var profileFile *os.File
	if *cpuProfile != "" {
		profileFile, err = os.Create(*cpuProfile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "could not create CPU profile:", err)
			os.Exit(1)
		}
		if err := pprof.StartCPUProfile(profileFile); err != nil {
			_ = profileFile.Close()
			fmt.Fprintln(os.Stderr, "could not start CPU profile:", err)
			os.Exit(1)
		}
	}

	_, runErr := program.Run()
	if profileFile != nil {
		pprof.StopCPUProfile()
		if closeErr := profileFile.Close(); closeErr != nil {
			fmt.Fprintln(os.Stderr, "could not close CPU profile:", closeErr)
		}
		fmt.Fprintln(os.Stderr, "CPU profile written to", *cpuProfile)
	}
	if runErr != nil {
		fmt.Fprintln(
			os.Stderr,
			"Zealot:",
			runErr,
		)

		os.Exit(1)
	}
}
