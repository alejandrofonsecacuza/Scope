package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// copyToClipboard puts text on the system clipboard. It tries the platform's
// clipboard tool first and falls back to OSC 52, an escape sequence most
// modern terminals (and tmux, and SSH sessions) turn into a clipboard write.
// It returns a short description of the method used.
func copyToClipboard(text string) string {
	var candidates [][]string
	switch {
	case runtime.GOOS == "darwin":
		candidates = [][]string{{"pbcopy"}}
	case runtime.GOOS == "windows":
		candidates = [][]string{{"clip"}}
	default:
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			candidates = append(candidates, []string{"wl-copy"})
		}
		if os.Getenv("DISPLAY") != "" {
			candidates = append(candidates, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
		}
		candidates = append(candidates, []string{"clip.exe"}) // WSL
	}
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if cmd.Run() == nil {
			return c[0]
		}
	}
	p.Copy(text)
	return "terminal (OSC 52)"
}
