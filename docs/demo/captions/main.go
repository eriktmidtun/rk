// Command captions turns the "# caption:" comments in a VHS tape into an ffmpeg filter that
// burns each caption into the bottom of the recording, from its comment to the next one.
//
//	captions demo.tape <font file> <dir> <video seconds> > filter.txt
//
// Each caption goes in its own file in dir, read with drawtext's textfile option, so no text
// needs escaping.
//
// VHS keeps no timestamps, so the times come from the tape itself: what Type types and how many
// keys it presses, plus every Sleep. Hidden parts don't count. Sleeps come through in real time,
// but typing and key presses come out faster than the typing speed says, by an amount that depends
// on the machine. So each of them gets an equal share of whatever time the video has left over
// after the sleeps.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type caption struct {
	text       string
	start, end float64
}

// mark is a point in the tape: the sleep before it, and how many characters and keys came before.
type mark struct {
	sleep   float64
	actions int
}

var keys = map[string]bool{
	"Enter": true, "Up": true, "Down": true, "Left": true, "Right": true, "Tab": true,
	"Space": true, "Backspace": true, "Delete": true, "Escape": true, "PageUp": true, "PageDown": true,
}

func main() {
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "usage: captions <tape> <font file> <dir> <video seconds>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	video, err := strconv.ParseFloat(os.Args[4], 64)
	if err != nil || video <= 0 {
		fmt.Fprintf(os.Stderr, "bad video length %q\n", os.Args[4])
		os.Exit(1)
	}
	caps, err := parse(string(data), video)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for i, c := range caps {
		if err := os.WriteFile(captionFile(os.Args[3], i), []byte(c.text), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Print(filter(caps, os.Args[2], os.Args[3]))
}

func captionFile(dir string, i int) string { return fmt.Sprintf("%s/caption-%02d.txt", dir, i) }

// parse returns the captions, timed for a video of the given length in seconds.
func parse(tape string, video float64) ([]caption, error) {
	var now mark
	hidden := false
	type pending struct {
		text       string
		start, end mark
	}
	var caps []pending
	for n, line := range strings.Split(tape, "\n") {
		line = strings.TrimSpace(line)
		if text, ok := strings.CutPrefix(line, "# caption:"); ok {
			if len(caps) > 0 && caps[len(caps)-1].end == (mark{}) {
				caps[len(caps)-1].end = now
			}
			if text = strings.TrimSpace(text); text != "" {
				caps = append(caps, pending{text: text, start: now})
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		toks := tokens(line)
		for i := 0; i < len(toks); i++ {
			cmd, _, _ := strings.Cut(toks[i], "@")
			var sleep float64
			var actions int
			switch {
			case cmd == "Hide":
				hidden = true
			case cmd == "Show":
				hidden = false
			case cmd == "Set":
				i = len(toks)
			case cmd == "Output" || cmd == "Require" || cmd == "Screenshot" || cmd == "Source":
				i++
			case cmd == "Sleep":
				i++
				d, err := time.ParseDuration(toks[i])
				if err != nil {
					return nil, fmt.Errorf("line %d: %v", n+1, err)
				}
				sleep = d.Seconds()
			case cmd == "Type":
				i++
				actions = len([]rune(toks[i]))
			case keys[cmd] || strings.HasPrefix(cmd, "Ctrl+") || strings.HasPrefix(cmd, "Alt+"):
				actions = 1
				if i+1 < len(toks) {
					if c, err := strconv.Atoi(toks[i+1]); err == nil {
						actions = c
						i++
					}
				}
			default:
				return nil, fmt.Errorf("line %d: unknown command %q", n+1, cmd)
			}
			if !hidden {
				now.sleep += sleep
				now.actions += actions
			}
		}
	}
	if len(caps) > 0 && caps[len(caps)-1].end == (mark{}) {
		caps[len(caps)-1].end = now
	}

	step := 0.0
	if now.actions > 0 && video > now.sleep {
		step = (video - now.sleep) / float64(now.actions)
	}
	at := func(m mark) float64 { return m.sleep + float64(m.actions)*step }
	out := make([]caption, len(caps))
	for i, c := range caps {
		out[i] = caption{text: c.text, start: at(c.start), end: at(c.end)}
	}
	return out, nil
}

// tokens splits a tape line on spaces, keeping quoted strings whole and unquoted.
func tokens(line string) []string {
	var out []string
	for line = strings.TrimSpace(line); line != ""; line = strings.TrimSpace(line) {
		if q := line[0]; q == '"' || q == '\'' || q == '`' {
			end := strings.IndexByte(line[1:], q)
			if end < 0 {
				return append(out, line[1:])
			}
			out = append(out, line[1:end+1])
			line = line[end+2:]
			continue
		}
		word, rest, _ := strings.Cut(line, " ")
		out = append(out, word)
		line = rest
	}
	return out
}

// filter is an ffmpeg filter graph for one input: the captions, then a GIF palette.
func filter(caps []caption, font, dir string) string {
	var b strings.Builder
	b.WriteString("[0:v]")
	for i, c := range caps {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "drawtext=fontfile=%s:textfile=%s:expansion=none:enable='between(t,%.2f,%.2f)'"+
			":x=(w-text_w)/2:y=h-text_h-36:fontsize=24:fontcolor=white:box=1:boxcolor=black@0.6:boxborderw=14",
			font, captionFile(dir, i), c.start, c.end)
	}
	b.WriteString(",fps=20,split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=none\n")
	return b.String()
}
