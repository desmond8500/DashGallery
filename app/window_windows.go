package main

import (
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	showWindow          = user32.NewProc("ShowWindow")
	isIconic            = user32.NewProc("IsIconic")
	setForegroundWindow = user32.NewProc("SetForegroundWindow")
)

const (
	swMaximize = 3
	swRestore  = 9
)

// Affiche la page dans une fenêtre WebView2 (moteur intégré à Windows) jusqu'à sa fermeture.
// Renvoie false si ce moteur est absent : l'appelant passe alors par le navigateur.
func runWindow(s *server, url, title, data string) bool {
	version, err := webviewloader.GetInstalledVersion()
	if err != nil || version == "" {
		log.Printf("WebView2 absent : %v", err)
		return false
	}
	// En cas d'échec, la bibliothèque écrit dans le journal puis quitte : on ouvre avant cela le navigateur.
	previous := log.Writer()
	log.SetOutput(fallbackWriter{previous, s, url})
	defer log.SetOutput(previous)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath: data, AutoFocus: true,
		WindowOptions: webview2.WindowOptions{Title: title, Width: 1280, Height: 800, Center: true, IconId: 1},
	})
	if w == nil {
		log.Print("fenêtre WebView2 impossible à créer")
		return false
	}
	hwnd := uintptr(w.Window())
	s.window = hwnd
	s.show = func() {
		w.Dispatch(func() {
			if r, _, _ := isIconic.Call(hwnd); r != 0 {
				_, _, _ = showWindow.Call(hwnd, swRestore)
			}
			_, _, _ = setForegroundWindow.Call(hwnd)
		})
	}
	_, _, _ = showWindow.Call(hwnd, swMaximize)
	w.Navigate(url)
	w.Run()
	return true
}

type fallbackWriter struct {
	io.Writer
	s   *server
	url string
}

func (f fallbackWriter) Write(b []byte) (int, error) {
	n, err := f.Writer.Write(b)
	if strings.Contains(string(b), "failed with") {
		f.s.show = func() { openBrowser(f.url) }
		openBrowser(f.url)
		f.s.waitPageClosed()
	}
	return n, err
}

func attachID(h uintptr) any { return h }

func openBrowser(url string) {
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err != nil {
		log.Print(err)
	}
}

// Ouvre en lecture sans empêcher le renommage ni la suppression (vidéo en cours de lecture).
func openShared(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		(*windows.SecurityAttributes)(unsafe.Pointer(nil)), windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// Au-delà de 260 caractères, Windows exige le préfixe \\?\
func longPath(p string) string {
	if len(p) < 248 || (len(p) > 1 && p[0] == '\\') {
		return p
	}
	return `\\?\` + p
}
