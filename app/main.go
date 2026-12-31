// DashGallery en application : un exécutable unique qui affiche la page index.html
// dans sa propre fenêtre et lui donne accès aux dossiers choisis sur le disque.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/ncruces/zenity"
)

// web/index.html est la page du dépôt, copiée par build.sh
//
//go:embed web/index.html bridge.js
var assets embed.FS

// Le port fait partie de l'identité de la page : le stockage du navigateur (sauvegardes,
// dossiers récents) en dépend, il doit donc rester le même d'un lancement à l'autre.
const defaultPort = 17843

func main() {
	browser := flag.Bool("navigateur", false, "ouvrir dans le navigateur par défaut plutôt que dans une fenêtre")
	noOpen := flag.Bool("serveur", false, "afficher l'adresse sans rien ouvrir")
	port := flag.Int("port", defaultPort, "port local")
	data := flag.String("donnees", "", "dossier des données de l'application")
	flag.Parse()

	if *data == "" {
		base, err := os.UserCacheDir() // %LocalAppData% sous Windows
		if err != nil {
			base = os.TempDir()
		}
		*data = filepath.Join(base, "DashGallery")
	}
	if err := os.MkdirAll(*data, 0o700); err != nil {
		fatal("Impossible de créer le dossier de l'application : " + err.Error())
	}
	if f, err := os.Create(filepath.Join(*data, "dashgallery.log")); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}

	page, err := assets.ReadFile("web/index.html")
	if err != nil {
		fatal(err.Error())
	}
	version := "?"
	if m := regexp.MustCompile(`const VERSION = '([^']+)'`).FindSubmatch(page); m != nil {
		version = string(m[1])
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		if showRunning(*port) {
			return // déjà lancée : sa fenêtre vient de passer au premier plan
		}
		fatal(fmt.Sprintf("Le port local %d est utilisé par un autre programme.\nFermez-le, ou lancez DashGallery avec l'option -port suivie d'un autre numéro.\n\n%v", *port, err))
	}

	s, err := newServer(page, filepath.Join(*data, "dossiers.json"), ln.Addr().String())
	if err != nil {
		fatal(err.Error())
	}
	srv := &http.Server{Handler: s}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
		}
	}()

	url := s.startURL()
	switch {
	case *noOpen:
		fmt.Println(url)
		s.show = func() {}
		select {}
	case *browser || !runWindow(s, url, "DashGallery "+version, filepath.Join(*data, "affichage")):
		s.show = func() { openBrowser(url) }
		openBrowser(url)
		s.waitPageClosed()
	}

	// Laisse se terminer les écritures en cours
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.closePages()
	_ = srv.Shutdown(ctx)
	s.dropWriters()
}

// Demande à une instance déjà lancée de se montrer.
func showRunning(port int) bool {
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/show", port), "text/plain", nil)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	return r.StatusCode == http.StatusNoContent && r.Header.Get("X-DashGallery") != ""
}

func fatal(msg string) {
	log.Print(msg)
	_ = zenity.Error(msg, zenity.Title("DashGallery"), zenity.ErrorIcon)
	os.Exit(1)
}
