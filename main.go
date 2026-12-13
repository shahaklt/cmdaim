package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

// version is set at build time: -ldflags "-X main.version=1.0.0"
var version = "dev"

func usage() {
	fmt.Printf(`cmdaim %s - an ASCII aim trainer that runs in your terminal

usage:
  cmdaim              open the menu (last mode pre-selected)
  cmdaim <mode>       jump straight into a mode, e.g.  cmdaim grid  /  cmdaim strafe
  cmdaim --list       list modes
  cmdaim --version    print the version

in game:   ESC pause | R restart | Ctrl+C quit
settings:  config + scores live in %s
`, version, dataDir())
}

func main() {
	var direct string
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "-h", "--help", "help", "/?":
			usage()
			return
		case "--version", "-v", "version":
			fmt.Println("cmdaim", version)
			return
		case "--list", "list", "-l":
			for i, m := range modes {
				key := " "
				if i < 10 {
					key = strconv.Itoa((i + 1) % 10)
				}
				fmt.Printf("  %s  %-12s %-13s %s\n", key, m.ID, m.Name, strings.ToLower(m.Group))
			}
			return
		case "--bench":
			r := 0
			if len(args) > i+2 {
				r, _ = strconv.Atoi(args[i+2])
			}
			bench(args[i+1], r)
			return
		case "--snap":
			snapshot(args[i+1:])
			return
		default:
			direct = a
		}
	}
	var start *Mode
	if direct != "" {
		if start = findMode(direct); start == nil {
			fmt.Fprintf(os.Stderr, "unknown mode %q — try: cmdaim --list\n", direct)
			os.Exit(2)
		}
	}
	cfg, sc := loadConfig(), loadScores()
	// test hook: override settings without touching the saved config
	if j := os.Getenv("CMDAIM_CFG"); j != "" && os.Getenv("CMDAIM_DEBUG") != "" {
		json.Unmarshal([]byte(j), cfg)
		noPersist = true
	}
	if err := initConsole(); err != nil {
		fmt.Fprintln(os.Stderr, "cmdaim needs an interactive terminal:", err)
		os.Exit(1)
	}
	defer restoreConsole()
	defer func() {
		if r := recover(); r != nil {
			restoreConsole()
			fmt.Fprintln(os.Stderr, "cmdaim crashed:", r)
			fmt.Fprintln(os.Stderr, string(debug.Stack()))
			os.Exit(1)
		}
	}()
	if h := cellAspectHint(); h > 1 && h < 3.5 && cfg.CellAspect == 2.0 {
		cfg.CellAspect = math.Round(h*50) / 50
	}
	startRawInput()
	startAudio()
	go readConsole()
	a := newApp(cfg, sc)
	if start != nil {
		a.startMode(start)
	}
	a.loop()
	setRawInput(false)
	cfg.Save()
}
