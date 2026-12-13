<p align="center">
  <img src="assets/banner.svg" alt="cmdaim: an ASCII aim trainer that lives in your terminal" width="100%">
</p>

<p align="center">
  <a href="https://github.com/shahaklt/cmdaim/releases/latest"><img src="https://img.shields.io/github/v/release/shahaklt/cmdaim?style=for-the-badge&color=00ff8c&labelColor=111111" alt="release"></a>
  <a href="https://github.com/shahaklt/cmdaim/releases"><img src="https://img.shields.io/github/downloads/shahaklt/cmdaim/total?style=for-the-badge&color=eeeeee&labelColor=111111" alt="downloads"></a>
  <img src="https://img.shields.io/badge/platform-windows%20%7C%20macos%20%7C%20linux-eeeeee?style=for-the-badge&labelColor=111111" alt="platforms">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/shahaklt/cmdaim?style=for-the-badge&color=eeeeee&labelColor=111111" alt="license"></a>
  <a href="https://github.com/shahaklt/cmdaim/stargazers"><img src="https://img.shields.io/github/stars/shahaklt/cmdaim?style=for-the-badge&color=00ff8c&labelColor=111111" alt="stars"></a>
</p>

<p align="center">
  <b>A real-time 3D aim trainer rendered entirely in ASCII.</b><br>
  Open it between rounds, warm up for 60 seconds, close it. One command, no launcher, no GPU.
</p>

---

## Install

**macOS / Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/shahaklt/cmdaim/main/install.sh | sh
```

**Windows** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/shahaklt/cmdaim/main/install.ps1 | iex
```

Then just run:

```sh
cmdaim            # menu
cmdaim grid       # jump straight into a mode (any prefix works)
cmdaim --list     # all modes
```

Both installers check the download against the release's SHA-256 checksums. Prefer to do it by hand? Grab an archive from [Releases](https://github.com/shahaklt/cmdaim/releases/latest), or `go install github.com/shahaklt/cmdaim@latest`.

## What it is

<p align="center">
  <img src="assets/gridlock.svg" alt="Gridlock mode" width="100%">
</p>

cmdaim ray-traces a 3D room and its targets every frame, then turns the picture into characters: brightness becomes `. : - = + * # % @`, and target edges get `/ \ [ ] _` so silhouettes stay sharp. Everything is greyscale **except your crosshair**, which is drawn in exact colour.

- **Game-accurate sensitivity.** It reads raw mouse counts (Raw Input on Windows, evdev on Linux, IOKit HID on macOS) and uses each game's real yaw value. Pick CS2, Valorant, Apex, Overwatch 2, Marvel Rivals, Call of Duty, TF2, Quake or a custom value, and your in-game sens feels identical. It also shows cm/360 and the matching sens in other games.
- **Built for between rounds.** Starts instantly and pauses the moment you tab away. While paused or unfocused it stops reading the mouse and stops drawing. It skips frames when nothing on screen changes, and uses at most a few CPU threads.
- **Low latency.** With *instant input*, a new frame starts the moment the mouse moves instead of waiting for the next frame. On Windows that measured about 4 ms from mouse event to frame on screen.
- **18 modes**, from grid flicking to reactive tracking (below).
- **Crosshair editor.** Cross, dot, T, circle styles. Hairline box-drawing or pixel-block rendering, any RGB colour, outline, outer lines, separate vertical length, hit marker, hit/miss colour flash, 3 save slots.
- **Graphics settings.** Particle amount, style, speed and gravity. Kill rings, score popups, 6 character sets, flat/shaded/hollow targets, brightness, grid, shadows, fog, and the HUD (full, minimal or off).
- **11 hit sounds and 4 miss sounds**, synthesized at startup (no audio files), with optional streak pitch.
- **Your stats.** Personal bests, averages and a history chart per mode.

## Modes

| Clicking | | Tracking | |
|---|---|---|---|
| **Gridlock** | 3 big targets on a 4x4 grid | **Strafe Track** | ADAD strafes with jumps |
| **Tile Rush** | small tiles on a wide grid | **Orbit Track** | orbiting target, speed changes and reversals |
| **Sixgrid** | 6 targets on a 5x5 grid | **Air Track** | smooth 3D flight paths |
| **Spider** | centre target, then a flick outward, repeat | **Switch Track** | 3 targets; track whichever one is lit |
| **Microflick** | tiny targets, tiny flicks | **Close Track** | fast, close-range reactive tracking |
| **Reflex** | one target at a time; reaction time is measured | | |
| **Motion** | bouncing moving targets | | |
| **Gridlock Mini** | Gridlock with small targets | | |
| **Burst** | clusters of four; clear them, flick to the next | | |
| **Shrink** | targets shrink away, so earlier hits score more | | |
| **Wide Flick** | targets anywhere in a 140° arc | | |
| **Headline** | strafing bodies; only headshots count | | |
| **Strafe Click** | click targets that strafe with sudden direction changes | | |

<p align="center">
  <img src="assets/motion.svg" alt="Motion mode" width="49%">
  <img src="assets/crosshair.svg" alt="Crosshair editor" width="49%">
</p>
<p align="center">
  <img src="assets/menu.svg" alt="Menu" width="49%">
  <img src="assets/settings.svg" alt="Graphics settings" width="49%">
</p>

## Controls

| | |
|---|---|
| Menu | `↑ ↓` select, `Enter` or `1`-`0` to play, `O` settings, `X` crosshair, `G` graphics, `Esc` quit |
| In a round | `Esc` pause, `R` restart |
| Results | `Enter` play again, `← →` next or previous mode, `Esc` menu |
| Anywhere | `Ctrl+C` quit |

## Platform notes

**Windows.** Works in the classic console (conhost). During a round it shrinks the console font to raise the resolution (High / Ultra / Max), then puts your font back afterwards. The cursor is pinned inside the window while you play.

**Linux.** Raw mouse input needs read access to `/dev/input`. Add yourself to the `input` group once, then log out and back in:

```sh
sudo usermod -aG input $USER
```

Note that this group can read every input device on the machine (including keyboards). If you'd rather not, cmdaim falls back to your terminal's mouse reporting. That works, but aim stops at the window edge. During a round the mouse is grabbed so clicks can't land in other windows; pausing or tabbing away releases it.

**macOS.** Raw input uses IOKit HID. If macOS asks, allow your terminal under *System Settings → Privacy & Security → Input Monitoring*. During a round the on-screen cursor is frozen in place so it can't drift off the terminal. Sounds play through `afplay`.

**Terminals.** Any modern terminal works. GPU-accelerated ones (Ghostty, kitty, WezTerm, Alacritty, iTerm2, Windows Terminal) give the highest frame rates. Zoom out (`Ctrl/Cmd -`) for more resolution. If targets look oval, adjust **Cell aspect** in settings until they're round. On macOS and Linux it's detected automatically when the terminal reports its pixel size.

Settings and scores are stored in your user config folder (`%APPDATA%\cmdaim`, `~/Library/Application Support/cmdaim`, or `~/.config/cmdaim`).

## Build from source

```sh
git clone https://github.com/shahaklt/cmdaim && cd cmdaim
go build -o cmdaim .
```

Pure Go, no cgo, so it cross-compiles to every platform from any machine (`./build.sh 1.0.0` builds all release archives).

## License

[MIT](LICENSE)
