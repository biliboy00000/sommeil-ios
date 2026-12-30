package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

const version = 1

// compilation augmente à chaque version livrée : une version plus récente remplace celle qui tourne.
const compilation = 3

type Serveur struct {
	mag   *Magasin
	sys   Systeme
	mu    sync.Mutex
	tels  map[*Telephone]bool
	arret *time.Timer // extinction ou redémarrage en attente
	code  string      // code à 6 chiffres pour relier un téléphone sans QR code
	rates int
}

type Telephone struct {
	ws       *websocket.Conn
	envoi    chan []byte
	enfonces map[string]bool // boutons de souris tenus, à relâcher si la liaison tombe
	numFocus atomic.Int64
	avant    Focus
	nom      string
}

type msg = map[string]any

func nouveauServeur(m *Magasin, s Systeme) *Serveur {
	return &Serveur{mag: m, sys: s, tels: map[*Telephone]bool{}, code: nouveauCode()}
}

func nouveauCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n)
}

func (s *Serveur) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", s.commandes)
	mux.HandleFunc("GET /ecran", s.ecran)
	mux.HandleFunc("POST /appairer", s.appairer)
	return mux
}

func (s *Serveur) autorise(r *http.Request) bool {
	k := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return subtle.ConstantTimeCompare([]byte(k), []byte(s.mag.Lire().Cle)) == 1
}

// appairer échange le code à 6 chiffres affiché sur le PC contre la clé. Cinq erreurs changent le code.
func (s *Serveur) appairer(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Code string `json:"code"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1000)).Decode(&q) != nil {
		http.Error(w, "demande incorrecte", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	ok := subtle.ConstantTimeCompare([]byte(q.Code), []byte(s.code)) == 1
	if ok {
		s.code, s.rates = nouveauCode(), 0
	} else if s.rates++; s.rates >= 5 {
		s.code, s.rates = nouveauCode(), 0
	}
	s.mu.Unlock()
	if !ok {
		time.Sleep(700 * time.Millisecond)
		http.Error(w, "code incorrect", http.StatusForbidden)
		return
	}
	c := s.mag.Lire()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(msg{"cle": c.Cle, "id": c.ID, "nom": nomPC()})
}

func nomPC() string {
	n, err := os.Hostname()
	if err != nil {
		return "PC"
	}
	return n
}

// ------------------------------------------------------------------ commandes

func (t *Telephone) dire(m msg) {
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	select {
	case t.envoi <- b:
	default: // téléphone qui ne lit plus : la liaison va tomber d'elle-même
	}
}

func (s *Serveur) direATous(m msg) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for t := range s.tels {
		t.dire(m)
	}
}

func (s *Serveur) nbTelephones() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.tels)
}

func (s *Serveur) infos() msg {
	c := s.mag.Lire()
	return msg{"t": "infos", "nom": nomPC(), "id": c.ID, "version": version, "ecrans": s.sys.Ecrans(),
		"ecran": s.ecranChoisi().ID, "verrouille": s.sys.Verrouille(), "mac": s.sys.AdressesMAC(), "boutons": c.Boutons}
}

func (s *Serveur) ecranChoisi() Ecran {
	l := s.sys.Ecrans()
	voulu := s.mag.Lire().Ecran
	var p Ecran
	for i, e := range l {
		if e.ID == voulu {
			return e
		}
		if i == 0 || e.Principal {
			p = e
		}
	}
	return p
}

func (s *Serveur) commandes(w http.ResponseWriter, r *http.Request) {
	if !s.autorise(r) {
		http.Error(w, "clé incorrecte", http.StatusForbidden)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(64 << 10)
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	t := &Telephone{ws: ws, envoi: make(chan []byte, 256), enfonces: map[string]bool{}}
	s.mu.Lock()
	s.tels[t] = true
	s.mu.Unlock()
	log.Println("téléphone connecté", r.RemoteAddr)
	defer func() {
		s.mu.Lock()
		delete(s.tels, t)
		s.mu.Unlock()
		for b := range t.enfonces {
			s.sys.BoutonSouris(b, false)
		}
		s.sys.CacherCible()
		log.Println("téléphone déconnecté", r.RemoteAddr)
	}()
	go func() {
		defer stop()
		vie := time.NewTicker(8 * time.Second)
		defer vie.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-t.envoi:
				c, fin := context.WithTimeout(ctx, 8*time.Second)
				err := ws.Write(c, websocket.MessageText, b)
				fin()
				if err != nil {
					return
				}
			case <-vie.C:
				c, fin := context.WithTimeout(ctx, 8*time.Second)
				err := ws.Ping(c)
				fin()
				if err != nil {
					return
				}
			}
		}
	}()
	t.dire(s.infos())
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var m Commande
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		if err := s.executer(t, m); err != nil {
			t.dire(msg{"t": "erreur", "message": err.Error()})
		}
	}
}

type Commande struct {
	T      string   `json:"t"`
	ID     string   `json:"id"`
	A      string   `json:"a"`
	B      string   `json:"b"`
	Appui  bool     `json:"appui"`
	X      *float64 `json:"x"`
	Y      *float64 `json:"y"`
	DX     float64  `json:"dx"`
	DY     float64  `json:"dy"`
	N      int      `json:"n"`
	Texte  string   `json:"texte"`
	K      []string `json:"k"`
	IDs    []uint64 `json:"ids"`
	App    string   `json:"app"`
	Garder bool     `json:"garder"`
}

func dans01(v float64) float64 { return max(0, min(1, v)) }

func borneInt(v float64, m int) int { return int(max(float64(-m), min(float64(m), v))) }

func (s *Serveur) placer(m Commande) {
	if m.X == nil || m.Y == nil {
		return
	}
	e := s.ecranChoisi()
	s.sys.PlacerSouris(e.X+int(dans01(*m.X)*float64(e.L-1)+0.5), e.Y+int(dans01(*m.Y)*float64(e.H-1)+0.5))
}

func (s *Serveur) executer(t *Telephone, m Commande) error {
	bouton := m.B
	if bouton != "droit" && bouton != "milieu" {
		bouton = "gauche"
	}
	switch m.T {
	case "infos":
		t.dire(s.infos())
	case "viser": // position absolue sur l'écran choisi, de 0 à 1
		s.placer(m)
	case "bouger":
		s.sys.BougerSouris(borneInt(m.DX, 4000), borneInt(m.DY, 4000))
	case "bouton":
		s.placer(m)
		if m.Appui {
			if bouton == "gauche" {
				s.retenirFocus(t)
			}
			t.enfonces[bouton] = true
			s.sys.BoutonSouris(bouton, true)
		} else {
			delete(t.enfonces, bouton)
			s.sys.BoutonSouris(bouton, false)
			if bouton == "gauche" {
				s.chercherSaisie(t)
			}
		}
	case "clic":
		s.placer(m)
		if bouton == "gauche" {
			s.retenirFocus(t)
		}
		for i := 0; i < max(1, min(m.N, 3)); i++ {
			s.sys.BoutonSouris(bouton, true)
			s.sys.BoutonSouris(bouton, false)
		}
		if bouton == "gauche" {
			s.chercherSaisie(t)
		}
	case "molette": // 120 = un cran
		s.placer(m)
		s.sys.Molette(borneInt(m.DX, 2400), borneInt(m.DY, 2400))
	case "texte":
		if len(m.Texte) > 8000 {
			return errors.New("texte trop long")
		}
		s.sys.Texte(m.Texte)
	case "touche":
		return s.sys.Touches(m.K, max(1, min(m.N, 100)))
	case "appuyer":
		for _, b := range s.mag.Lire().Boutons {
			if b.ID == m.ID {
				go func() {
					if err := s.agir(b); err != nil {
						t.dire(msg{"t": "erreur", "message": err.Error()})
					}
				}()
				return nil
			}
		}
		return errors.New("ce bouton n'existe plus")
	case "icone":
		b, err := s.mag.Icone(m.ID)
		if err != nil {
			return errors.New("icône introuvable")
		}
		t.dire(msg{"t": "icone", "id": m.ID, "png": base64.StdEncoding.EncodeToString(b)})
	case "alimentation":
		return s.alimentation(m.A)
	case "cinema_preparer":
		go func() { t.dire(msg{"t": "fenetres", "liste": s.fenetres()}) }()
	case "garder":
		return s.mag.Changer(func(c *Config) {
			var l []string
			for _, a := range c.Garder {
				if !strings.EqualFold(a, m.App) {
					l = append(l, a)
				}
			}
			if m.Garder && m.App != "" {
				l = append(l, m.App)
			}
			c.Garder = l
		})
	case "cinema":
		go func() { t.dire(s.cinema()) }()
	case "cinema_forcer":
		go func() {
			s.sys.ForcerFermeture(m.IDs)
			time.Sleep(800 * time.Millisecond)
			t.dire(msg{"t": "cinema", "restantes": s.aFermer(), "fermees": len(m.IDs), "nuit": ""})
		}()
	case "cible": // repère affiché sur l'écran pendant la calibration
		if m.X == nil || m.Y == nil {
			s.sys.CacherCible()
			return nil
		}
		e := s.ecranChoisi()
		s.sys.MontrerCible(e.X+int(dans01(*m.X)*float64(e.L)), e.Y+int(dans01(*m.Y)*float64(e.H)))
	case "choisir_ecran":
		for _, e := range s.sys.Ecrans() {
			if e.ID == m.ID {
				if err := s.mag.Changer(func(c *Config) { c.Ecran = m.ID }); err != nil {
					return err
				}
				s.direATous(s.infos())
				return nil
			}
		}
		return errors.New("cet écran n'est plus branché")
	default:
		return errors.New("commande inconnue : " + m.T)
	}
	return nil
}

// agir exécute l'action d'un bouton (depuis le téléphone, ou « Tester » dans l'éditeur).
func (s *Serveur) agir(b Bouton) error {
	e := s.ecranChoisi()
	switch b.Action.Type {
	case "site":
		return s.sys.OuvrirSite(b.Action.Valeur, b.Nom, e)
	case "programme":
		return s.sys.Lancer(b.Action.Valeur, b.Action.Args, b.Nom, e)
	case "steam":
		return s.sys.Steam()
	case "ghelper":
		return s.modeGHelper(b.Action.Valeur)
	case "bureau":
		s.sys.Bureau()
	case "raccourci":
		noms, err := decouperRaccourci(b.Action.Valeur)
		if err != nil {
			return err
		}
		return s.sys.Touches(noms, 1)
	default:
		return errors.New("ce bouton ouvre un écran sur le téléphone")
	}
	return nil
}

func (s *Serveur) alimentation(a string) error {
	s.mu.Lock()
	if s.arret != nil {
		s.arret.Stop()
		s.arret = nil
	}
	s.mu.Unlock()
	const delai = 10
	switch a {
	case "annuler":
		s.direATous(msg{"t": "arret", "a": "", "s": 0})
	case "eteindre", "redemarrer":
		s.mu.Lock()
		s.arret = time.AfterFunc(delai*time.Second, func() {
			if err := s.sys.Alimentation(a); err != nil {
				s.direATous(msg{"t": "erreur", "message": err.Error()})
			}
		})
		s.mu.Unlock()
		s.direATous(msg{"t": "arret", "a": a, "s": delai})
	case "veille", "verrouiller", "ecran":
		time.AfterFunc(700*time.Millisecond, func() {
			if err := s.sys.Alimentation(a); err != nil {
				s.direATous(msg{"t": "erreur", "message": err.Error()})
			}
		})
	default:
		return errors.New("action inconnue")
	}
	return nil
}

// ------------------------------------------------------------------ mode cinéma

func (s *Serveur) fenetres() []Fenetre {
	garder := map[string]bool{}
	for _, a := range s.mag.Lire().Garder {
		garder[strings.ToLower(a)] = true
	}
	l := s.sys.Fenetres()
	for i := range l {
		l[i].Garder = garder[strings.ToLower(l[i].App)]
	}
	if l == nil {
		l = []Fenetre{}
	}
	return l
}

func (s *Serveur) aFermer() []Fenetre {
	l := []Fenetre{}
	for _, f := range s.fenetres() {
		if !f.Garder {
			l = append(l, f)
		}
	}
	return l
}

// cinema demande poliment à chaque fenêtre de se fermer : une app avec un travail non enregistré pose
// sa question et reste ouverte. Rien n'est tué sans l'accord explicite donné sur le téléphone.
func (s *Serveur) cinema() msg {
	voulues := s.aFermer()
	ids := []uint64{}
	for _, f := range voulues {
		ids = append(ids, f.ID)
	}
	s.sys.Fermer(ids)
	nuit := "deja"
	if etait, err := s.sys.CouperEclairageNuit(); err != nil {
		log.Println("éclairage nocturne :", err)
		nuit = "erreur"
	} else if etait {
		nuit = "coupe"
	}
	var restantes []Fenetre
	for i := 0; i < 16; i++ {
		time.Sleep(250 * time.Millisecond)
		if restantes = s.aFermer(); len(restantes) == 0 {
			break
		}
	}
	return msg{"t": "cinema", "restantes": restantes, "fermees": max(0, len(voulues)-len(restantes)), "nuit": nuit}
}

// ------------------------------------------------------------------ clavier automatique

func (s *Serveur) retenirFocus(t *Telephone) {
	pret := make(chan Focus, 1)
	go func() { pret <- s.sys.Focus() }()
	select {
	case t.avant = <-pret:
	case <-time.After(40 * time.Millisecond): // ne retarde jamais le clic
		t.avant = Focus{}
	}
}

// chercherSaisie regarde, après un clic, si un champ de texte attend le clavier. Un champ qui avait
// déjà le focus ne compte que si l'on a cliqué dedans.
func (s *Serveur) chercherSaisie(t *Telephone) {
	num := t.numFocus.Add(1)
	avant := t.avant
	cx, cy := s.sys.PositionSouris()
	go func() {
		for _, attente := range []int{90, 160, 250, 400} {
			time.Sleep(time.Duration(attente) * time.Millisecond)
			if t.numFocus.Load() != num {
				return
			}
			f := s.sys.Focus()
			if f.Saisie && (saisieVisee(f, cx, cy) || (avant.Cle != "" && f.Cle != avant.Cle)) {
				e := s.ecranChoisi()
				t.dire(msg{"t": "saisie", "actif": true,
					"x": dans01(float64(f.X-e.X) / float64(e.L)), "y": dans01(float64(f.Y-e.Y) / float64(e.H)),
					"l": dans01(float64(f.L) / float64(e.L)), "h": dans01(float64(f.H) / float64(e.H))})
				return
			}
		}
		if t.numFocus.Load() == num {
			t.dire(msg{"t": "saisie", "actif": false})
		}
	}()
}

func saisieVisee(f Focus, x, y int) bool {
	const marge = 14
	if f.L <= 0 || f.H <= 0 {
		return true // certaines apps ne donnent pas la position du champ
	}
	return x >= f.X-marge && x <= f.X+f.L+marge && y >= f.Y-marge && y <= f.Y+f.H+marge
}

// ------------------------------------------------------------------ image de l'écran

type vue struct {
	T  string  `json:"t"`
	X  float64 `json:"x"` // zone regardée, de 0 à 1
	Y  float64 `json:"y"`
	L  float64 `json:"l"`
	H  float64 `json:"h"`
	PX int     `json:"px"` // largeur utile sur le téléphone, en pixels
}

// ecran envoie des images JPEG de la zone regardée. Au plus deux images en route : si le Wi-Fi ralentit,
// on en envoie moins (et plus légères) au lieu de prendre du retard.
func (s *Serveur) ecran(w http.ResponseWriter, r *http.Request) {
	if !s.autorise(r) {
		http.Error(w, "clé incorrecte", http.StatusForbidden)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx, stop := context.WithCancel(r.Context())
	defer stop()

	var mu sync.Mutex
	v := vue{L: 1, H: 1, PX: 1280}
	envois := []time.Time{}
	retard := 40 * time.Millisecond
	recu := make(chan struct{}, 8)
	go func() {
		defer stop()
		for {
			_, b, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var n vue
			if json.Unmarshal(b, &n) != nil {
				continue
			}
			mu.Lock()
			if n.T == "recu" && len(envois) > 0 {
				retard = (retard*3 + time.Since(envois[0])) / 4
				envois = envois[1:]
			} else if n.T == "vue" && n.L > 0.02 && n.H > 0.02 {
				v = n
			}
			mu.Unlock()
			select {
			case recu <- struct{}{}:
			default:
			}
		}
	}()

	log.Println("image de l'écran demandée", r.RemoteAddr)
	envoyees := 0
	defer func() { log.Println("image de l'écran fermée,", envoyees, "images") }()
	var cap Capture
	var derniere uint64
	var derniereVue vue
	var pleine time.Time
	erreurs := 0
	for ctx.Err() == nil {
		debut := time.Now()
		mu.Lock()
		vu, enRoute, lent := v, len(envois), retard
		mu.Unlock()
		if enRoute >= 2 {
			select {
			case <-recu:
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
				return // plus de nouvelles du téléphone
			}
			continue
		}
		e := s.ecranChoisi()
		entier := vu.L > 0.98 && vu.H > 0.98
		typ := byte(1)
		// Zoomé : on rafraîchit aussi l'image entière de temps en temps, visible pendant qu'on se déplace.
		if entier || time.Since(pleine) > 1200*time.Millisecond {
			typ = 0
		}
		x, y, l, h := e.X, e.Y, e.L, e.H
		if typ == 1 {
			x0, y0 := dans01(vu.X), dans01(vu.Y)
			x1, y1 := dans01(vu.X+vu.L), dans01(vu.Y+vu.H)
			x, y = e.X+int(x0*float64(e.L)), e.Y+int(y0*float64(e.H))
			l, h = max(16, int((x1-x0)*float64(e.L))), max(16, int((y1-y0)*float64(e.H)))
			l, h = min(l, e.X+e.L-x), min(h, e.Y+e.H-y)
		}
		if err := s.sys.Capturer(&cap, x, y, l, h); err != nil {
			if erreurs++; erreurs == 5 {
				c, fin := context.WithTimeout(ctx, 3*time.Second)
				_ = ws.Write(c, websocket.MessageText, []byte(`{"t":"verrouille"}`))
				fin()
			}
			time.Sleep(200 * time.Millisecond)
			continue
		}
		erreurs = 0
		// L'image entière intercalée pendant un zoom ne compte pas dans la détection de changement.
		if typ == 1 || entier {
			if n := empreinte(cap.Pix); n == derniere && vu == derniereVue {
				if entier || time.Since(pleine) < time.Second {
					time.Sleep(25 * time.Millisecond)
					continue
				}
			} else {
				derniere, derniereVue = n, vu
			}
		}
		px, q := max(320, min(vu.PX, 2600)), 72
		if typ == 0 && !entier {
			px, q = 1000, 50
		}
		if lent > 130*time.Millisecond {
			px, q = px*3/4, 58
		}
		if lent > 260*time.Millisecond {
			px, q = px*2/3, 45
		}
		if typ == 0 {
			pleine = time.Now()
		}
		im := reduire(&cap, px)
		en := make([]byte, 9)
		en[0] = typ
		n16 := func(v, o, t int) uint16 { return uint16((v - o) * 65535 / t) }
		binary.BigEndian.PutUint16(en[1:], n16(x, e.X, e.L))
		binary.BigEndian.PutUint16(en[3:], n16(y, e.Y, e.H))
		binary.BigEndian.PutUint16(en[5:], uint16(l*65535/e.L))
		binary.BigEndian.PutUint16(en[7:], uint16(h*65535/e.H))
		b, err := enJPEG(im, q, en)
		if err != nil {
			return
		}
		mu.Lock()
		envois = append(envois, time.Now())
		mu.Unlock()
		c, fin := context.WithTimeout(ctx, 6*time.Second)
		err = ws.Write(c, websocket.MessageBinary, b)
		fin()
		if err != nil {
			return
		}
		envoyees++
		if reste := 33*time.Millisecond - time.Since(debut); reste > 0 {
			time.Sleep(reste)
		}
	}
}
