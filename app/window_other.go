//go:build !windows

package main

import (
	"log"
	"os"
	"os/exec"
	"runtime"
)

// Fenêtre d'application d'un navigateur Chromium s'il y en a un, sinon navigateur par défaut.
func runWindow(s *server, url, title, data string) bool {
	names := []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}
	if runtime.GOOS == "darwin" {
		names = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	}
	for _, n := range names {
		p, err := exec.LookPath(n)
		if err != nil {
			continue
		}
		open := func() *exec.Cmd {
			return exec.Command(p, "--app="+url, "--user-data-dir="+data, "--no-first-run", "--no-default-browser-check")
		}
		s.show = func() { _ = open().Start() }
		if err := open().Run(); err != nil {
			log.Printf("%s : %v", n, err)
			continue
		}
		return true
	}
	return false
}

func attachID(h uintptr) any { return int(h) }

func openBrowser(url string) {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	if err := exec.Command(cmd, url).Start(); err != nil {
		log.Print(err)
	}
}

func openShared(path string) (*os.File, error) { return os.Open(path) }
