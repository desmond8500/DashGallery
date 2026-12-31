package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ncruces/zenity"
)

const cookieName = "dashgallery"

// Une plage vidéo est servie par morceaux : le navigateur n'ouvre que six connexions à la fois,
// et des vidéos en pause les garderaient toutes occupées.
const maxChunk = 1 << 20

type server struct {
	page   []byte
	addr   string
	token  string
	mux    *http.ServeMux
	show   func()  // met la fenêtre au premier plan
	window uintptr // fenêtre propriétaire du sélecteur de dossier

	mu        sync.Mutex
	rootsFile string
	roots     map[string]string // identifiant -> chemin d'un dossier choisi par l'utilisateur
	writers   map[string]*writer
	picking   bool

	pages    int
	lastPage time.Time
	quit     chan struct{}
}

// Écriture en cours : un fichier temporaire, qui remplace la cible à la fin.
type writer struct {
	f      *os.File
	target string
}

func newServer(page []byte, rootsFile, addr string) (*server, error) {
	s := &server{
		page:  bytes.Replace(page, []byte("<head>"), []byte(`<head><script src="/bridge.js"></script>`), 1),
		addr:  addr,
		token: rand.Text(), mux: http.NewServeMux(), show: func() {},
		rootsFile: rootsFile, roots: map[string]string{}, writers: map[string]*writer{},
		quit: make(chan struct{}),
	}
	if b, err := os.ReadFile(rootsFile); err == nil {
		if err := json.Unmarshal(b, &s.roots); err != nil || s.roots == nil {
			s.roots = map[string]string{}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	s.mux.HandleFunc("GET /{$}", s.index)
	s.mux.HandleFunc("GET /bridge.js", s.bridge)
	s.mux.HandleFunc("GET /alive", s.alive)
	s.mux.HandleFunc("GET /f/{root}/{path...}", s.file)
	for name, h := range map[string]func(*http.Request) (any, error){
		"pick": s.pick, "check": s.check, "list": s.list, "get": s.get, "remove": s.remove,
		"move": s.move, "write": s.write, "append": s.append, "close": s.close, "abort": s.abort,
	} {
		s.mux.HandleFunc("POST /api/"+name, func(w http.ResponseWriter, r *http.Request) { reply(w, r, h) })
	}
	return s, nil
}

func (s *server) startURL() string { return "http://" + s.addr + "/?k=" + s.token }

// Seule la page de l'application a accès au serveur : l'hôte est vérifié, et chaque requête
// doit porter le jeton tiré au lancement.
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-DashGallery", "1")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Host != s.addr {
		http.Error(w, "hôte refusé", http.StatusForbidden)
		return
	}
	if r.Method == "POST" && r.URL.Path == "/show" {
		s.show()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/" && s.valid(r.URL.Query().Get("k")) {
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	c, err := r.Cookie(cookieName)
	if err != nil || !s.valid(c.Value) || (r.Method == "POST" && r.Header.Get("Origin") != "http://"+s.addr) {
		http.Error(w, "Accès refusé. Relancez DashGallery.", http.StatusForbidden)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *server) valid(k string) bool {
	return subtle.ConstantTimeCompare([]byte(k), []byte(s.token)) == 1
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.page)
}

func (s *server) bridge(w http.ResponseWriter, r *http.Request) {
	b, _ := assets.ReadFile("bridge.js")
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

/* ---------- Présence de la page (mode navigateur) ---------- */

func (s *server) alive(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.pages++
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()
	select {
	case <-r.Context().Done():
	case <-s.quit:
	}
	s.mu.Lock()
	s.pages--
	s.lastPage = time.Now()
	s.mu.Unlock()
}

func (s *server) closePages() { close(s.quit) }

// Attend que la page ouverte dans le navigateur soit fermée depuis quelques secondes.
func (s *server) waitPageClosed() {
	s.mu.Lock()
	s.lastPage = time.Now().Add(time.Minute) // le temps que le navigateur démarre
	s.mu.Unlock()
	for {
		time.Sleep(time.Second)
		s.mu.Lock()
		done := s.pages == 0 && time.Since(s.lastPage) > 10*time.Second
		s.mu.Unlock()
		if done {
			return
		}
	}
}

/* ---------- Erreurs, au format attendu par la page (noms de DOMException) ---------- */

type apiError struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return e.Message }

func toAPIError(err error) *apiError {
	var a *apiError
	switch {
	case errors.As(err, &a):
		return a
	case errors.Is(err, fs.ErrNotExist):
		return &apiError{"NotFoundError", "fichier ou dossier introuvable."}
	case errors.Is(err, fs.ErrPermission):
		return &apiError{"NoModificationAllowedError", "accès refusé par le système."}
	}
	var pe *fs.PathError
	var le *os.LinkError
	msg := err.Error()
	if errors.As(err, &pe) {
		msg = pe.Err.Error()
	} else if errors.As(err, &le) {
		msg = le.Err.Error()
	}
	return &apiError{"InvalidStateError", msg}
}

func reply(w http.ResponseWriter, r *http.Request, h func(*http.Request) (any, error)) {
	v, err := h(r)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		v = toAPIError(err)
	}
	_ = json.NewEncoder(w).Encode(v)
}

/* ---------- Chemins ---------- */

// Traduit un chemin de la page (séparé par des /) en chemin réel, sans sortir du dossier choisi.
func (s *server) resolve(root, path string) (string, error) {
	s.mu.Lock()
	base, ok := s.roots[root]
	s.mu.Unlock()
	if !ok {
		return "", &apiError{"NotAllowedError", "ce dossier n'a pas été ouvert dans DashGallery."}
	}
	if path == "" {
		return base, nil
	}
	for seg := range strings.SplitSeq(path, "/") {
		bad := seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "\\\x00")
		if runtime.GOOS == "windows" {
			bad = bad || strings.ContainsAny(seg, `:*?"<>|`) || strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ")
		}
		if bad {
			return "", &apiError{"TypeError", fmt.Sprintf("nom non autorisé : « %s ».", seg)}
		}
	}
	local := filepath.FromSlash(path)
	if !filepath.IsLocal(local) { // couvre aussi les noms réservés de Windows (CON, NUL...)
		return "", &apiError{"TypeError", fmt.Sprintf("nom non autorisé : « %s ».", path)}
	}
	return filepath.Join(base, local), nil
}

func (s *server) target(r *http.Request) (string, error) {
	return s.resolve(r.FormValue("root"), r.FormValue("path"))
}

type entry struct {
	Name     string `json:"name"`
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

func toEntry(name string, fi fs.FileInfo) entry {
	return entry{name, fi.IsDir(), fi.Size(), fi.ModTime().UnixMilli()}
}

/* ---------- Opérations ---------- */

func (s *server) pick(r *http.Request) (any, error) {
	s.mu.Lock()
	if s.picking {
		s.mu.Unlock()
		return nil, &apiError{"AbortError", "sélection déjà en cours."}
	}
	s.picking = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.picking = false; s.mu.Unlock() }()

	opts := []zenity.Option{zenity.Directory(), zenity.Title("Choisir un dossier"), zenity.Context(r.Context())}
	if s.window != 0 {
		opts = append(opts, zenity.Attach(attachID(s.window)))
	}
	dir, err := zenity.SelectFile(opts...)
	if errors.Is(err, zenity.ErrCanceled) {
		return nil, &apiError{"AbortError", "sélection annulée."}
	} else if err != nil {
		return nil, err
	}
	return s.addRoot(dir)
}

// Enregistre un dossier choisi. Le même dossier garde toujours le même identifiant.
func (s *server) addRoot(dir string) (any, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, &apiError{"TypeMismatchError", "ce n'est pas un dossier."}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := ""
	for k, p := range s.roots {
		if p == dir {
			id = k
		} else if other, err := os.Stat(p); err == nil && os.SameFile(fi, other) {
			id = k
		}
	}
	if id == "" {
		id = rand.Text()
		s.roots[id] = dir
		b, _ := json.MarshalIndent(s.roots, "", "  ")
		if err := os.WriteFile(s.rootsFile, b, 0o600); err != nil {
			return nil, err
		}
	}
	name := filepath.Base(dir)
	if name == string(filepath.Separator) || name == "." { // racine d'un disque
		name = strings.TrimRight(filepath.VolumeName(dir), `\`)
		if name == "" {
			name = dir
		}
	}
	return map[string]string{"root": id, "name": name}, nil
}

func (s *server) check(r *http.Request) (any, error) {
	p, err := s.resolve(r.FormValue("root"), "")
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(p); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, &apiError{"NotFoundError", "le dossier " + p + " est introuvable."}
		}
		return nil, err
	}
	return true, nil
}

func (s *server) list(r *http.Request) (any, error) {
	p, err := s.target(r)
	if err != nil {
		return nil, err
	}
	list, err := os.ReadDir(p)
	if err != nil {
		return nil, err
	}
	out := make([]entry, 0, len(list))
	for _, e := range list {
		fi, err := e.Info()
		if err != nil {
			continue // supprimé entre-temps
		}
		if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			link := fi.Mode()&fs.ModeSymlink != 0
			if fi, err = os.Stat(filepath.Join(p, e.Name())); err != nil || (link && fi.IsDir()) {
				continue // lien cassé, ou dossier lié : risque de boucle
			}
		}
		if fi.IsDir() || fi.Mode().IsRegular() || fi.Mode()&fs.ModeIrregular != 0 {
			out = append(out, toEntry(e.Name(), fi))
		}
	}
	return out, nil
}

// Donne un fichier (dir=0) ou un dossier (dir=1), créé au besoin.
func (s *server) get(r *http.Request) (any, error) {
	p, err := s.target(r)
	if err != nil {
		return nil, err
	}
	dir, create := r.FormValue("dir") == "1", r.FormValue("create") == "1"
	fi, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) && create {
		if dir {
			err = os.Mkdir(p, 0o777)
		} else {
			var f *os.File
			if f, err = os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0o666); err == nil {
				err = f.Close()
			}
		}
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		fi, err = os.Stat(p)
	}
	if err != nil {
		return nil, err
	}
	if fi.IsDir() != dir {
		return nil, &apiError{"TypeMismatchError", "un fichier et un dossier portent le même nom."}
	}
	return toEntry(filepath.Base(p), fi), nil
}

func (s *server) remove(r *http.Request) (any, error) {
	if r.FormValue("path") == "" {
		return nil, &apiError{"NotAllowedError", "le dossier ouvert ne peut pas être supprimé."}
	}
	p, err := s.target(r)
	if err != nil {
		return nil, err
	}
	if r.FormValue("recursive") == "1" {
		if _, err := os.Lstat(p); err != nil {
			return nil, err
		}
		return true, os.RemoveAll(p)
	}
	return true, retry(func() error { return os.Remove(p) })
}

func (s *server) move(r *http.Request) (any, error) {
	from, err := s.target(r)
	if err != nil {
		return nil, err
	}
	to, err := s.resolve(r.FormValue("root"), r.FormValue("to"))
	if err != nil {
		return nil, err
	}
	if r.FormValue("path") == "" || r.FormValue("to") == "" {
		return nil, &apiError{"NotAllowedError", "le dossier ouvert ne peut pas être déplacé."}
	}
	src, err := os.Lstat(from)
	if err != nil {
		return nil, err
	}
	// Jamais d'écrasement ; un simple changement de casse désigne le même fichier
	if dst, err := os.Lstat(to); err == nil && !(os.SameFile(src, dst) && strings.EqualFold(from, to)) {
		return nil, &apiError{"InvalidModificationError", "un fichier porte déjà ce nom dans la destination."}
	}
	return true, retry(func() error { return os.Rename(from, to) })
}

// Sous Windows, un antivirus ou l'indexation peut tenir un fichier un court instant.
func retry(fn func() error) (err error) {
	for wait := 50 * time.Millisecond; ; wait *= 2 {
		if err = fn(); err == nil || runtime.GOOS != "windows" || errors.Is(err, fs.ErrNotExist) || wait > time.Second {
			return err
		}
		time.Sleep(wait)
	}
}

/* ---------- Écriture ---------- */

func (s *server) write(r *http.Request) (any, error) {
	p, err := s.target(r)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".dashgallery-*.tmp")
	if err != nil {
		return nil, err
	}
	id := rand.Text()
	s.mu.Lock()
	s.writers[id] = &writer{f, p}
	s.mu.Unlock()
	return id, nil
}

func (s *server) takeWriter(r *http.Request, remove bool) (*writer, error) {
	id := r.URL.Query().Get("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.writers[id]
	if w == nil {
		return nil, &apiError{"InvalidStateError", "écriture déjà terminée."}
	}
	if remove {
		delete(s.writers, id)
	}
	return w, nil
}

func (s *server) append(r *http.Request) (any, error) {
	w, err := s.takeWriter(r, false)
	if err != nil {
		return nil, err
	}
	n, err := io.Copy(w.f, r.Body)
	return n, err
}

func (s *server) close(r *http.Request) (any, error) {
	w, err := s.takeWriter(r, true)
	if err != nil {
		return nil, err
	}
	err = w.f.Sync()
	if e := w.f.Close(); err == nil {
		err = e
	}
	if err == nil {
		mode := fs.FileMode(0o644) // CreateTemp crée en 0600
		if fi, e := os.Stat(w.target); e == nil {
			mode = fi.Mode().Perm()
		}
		_ = os.Chmod(w.f.Name(), mode)
		err = retry(func() error { return os.Rename(w.f.Name(), w.target) })
	}
	if err != nil {
		_ = os.Remove(w.f.Name())
	}
	return true, err
}

func (w *writer) drop() {
	_ = w.f.Close()
	_ = os.Remove(w.f.Name())
}

func (s *server) abort(r *http.Request) (any, error) {
	w, err := s.takeWriter(r, true)
	if err != nil {
		return nil, err
	}
	w.drop()
	return true, nil
}

func (s *server) dropWriters() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.writers {
		w.drop()
	}
}

/* ---------- Lecture d'un fichier ---------- */

var mimes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".bmp": "image/bmp", ".svg": "image/svg+xml", ".mp4": "video/mp4", ".m4v": "video/mp4",
	".webm": "video/webm", ".ogv": "video/ogg", ".mov": "video/quicktime", ".mkv": "video/x-matroska",
	".json": "application/json",
}

func (s *server) file(w http.ResponseWriter, r *http.Request) {
	fail := func(err error) {
		e := toAPIError(err)
		w.Header().Set("X-Error", url.QueryEscape(e.Name))
		http.Error(w, e.Message, http.StatusNotFound)
	}
	p, err := s.resolve(r.PathValue("root"), r.PathValue("path"))
	if err != nil {
		fail(err)
		return
	}
	f, err := openShared(p)
	if err != nil {
		fail(err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		fail(fs.ErrNotExist)
		return
	}
	ext := strings.ToLower(filepath.Ext(p))
	ct := mimes[ext]
	if ct == "" {
		if ct = mime.TypeByExtension(ext); ct == "" {
			ct = "application/octet-stream"
		}
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	if strings.HasPrefix(ct, "video/") {
		capRange(r)
	}
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// Raccourcit « bytes=N- » à un morceau ; le navigateur demande la suite quand il en a besoin.
func capRange(r *http.Request) {
	from, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes=")
	if from, ok2 := strings.CutSuffix(from, "-"); ok && ok2 {
		if n, err := strconv.ParseInt(from, 10, 64); err == nil {
			r.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", n, n+maxChunk-1))
		}
	}
}
