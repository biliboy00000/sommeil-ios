//go:build !windows

package main

// Ordinateur simulé : sert à essayer l'app iPhone et l'éditeur sans PC Windows. Aucune action réelle.

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

type simu struct {
	mu         sync.Mutex
	x, y       int
	fen        []Fenetre
	saisie     bool
	demarre    bool
	t0         time.Time
	nuit       bool
	ghelper    string
	dernTouche string
}

func nouveauSysteme() Systeme {
	return &simu{x: 960, y: 540, t0: time.Now(), nuit: true, fen: []Fenetre{
		{ID: 1, Titre: "Vacances - Google Chrome", App: "chrome.exe"},
		{ID: 2, Titre: "Discord", App: "Discord.exe"},
		{ID: 3, Titre: "*Sans titre - Bloc-notes", App: "Notepad.exe"},
	}}
}

func (s *simu) Ecrans() []Ecran {
	return []Ecran{{ID: "1", Nom: "Écran 1", L: 1920, H: 1080, Principal: true}, {ID: "2", Nom: "Télé", X: 1920, L: 1920, H: 1080}}
}
func (s *simu) PlacerSouris(x, y int) { s.mu.Lock(); s.x, s.y = x, y; s.mu.Unlock() }
func (s *simu) PositionSouris() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.x, s.y
}
func (s *simu) BougerSouris(dx, dy int) {
	s.mu.Lock()
	s.x, s.y = max(0, min(1919, s.x+dx)), max(0, min(1079, s.y+dy))
	s.mu.Unlock()
}
func (s *simu) BoutonSouris(b string, a bool) { log.Println("bouton", b, a) }
func (s *simu) Molette(dx, dy int)            { log.Println("molette", dx, dy) }
func (s *simu) Texte(t string)                { log.Println("texte", t) }
func (s *simu) Touches(n []string, f int) error {
	if _, err := decouperRaccourci(strings.Join(n, "+")); err != nil {
		return err
	}
	log.Println("touches", n, f)
	s.mu.Lock()
	for touche, mode := range map[string]string{"f16": "2", "f17": "0", "f18": "1"} {
		if strings.Join(n, "+") == "ctrl+maj+alt+"+touche {
			s.ghelper = `{"performance_mode":` + mode + `}`
		}
	}
	s.mu.Unlock()
	return nil
}
func (s *simu) OuvrirSite(u, t string, e Ecran) error { log.Println("site", u); return nil }
func (s *simu) Lancer(v, a, t string, e Ecran) error  { log.Println("programme", v, a); return nil }
func (s *simu) Steam() error                          { log.Println("steam"); return nil }
func (s *simu) Bureau()                               { log.Println("bureau") }
func (s *simu) Fenetres() []Fenetre {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Fenetre{}, s.fen...)
}
func (s *simu) retirer(ids []uint64, tout bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var l []Fenetre
	for _, f := range s.fen {
		part := false
		for _, i := range ids {
			part = part || i == f.ID && (tout || !strings.HasPrefix(f.Titre, "*"))
		}
		if !part {
			l = append(l, f)
		}
	}
	s.fen = l
}
func (s *simu) Fermer(ids []uint64)          { s.retirer(ids, false) }
func (s *simu) ForcerFermeture(ids []uint64) { s.retirer(ids, true) }
func (s *simu) CouperEclairageNuit() (bool, error) {
	e := s.nuit
	s.nuit = false
	return e, nil
}
func (s *simu) Alimentation(a string) error { log.Println("alimentation", a); return nil }
func (s *simu) Verrouille() bool            { return false }

// Focus : la barre de recherche dessinée en haut de l'écran simulé.
func (s *simu) Focus() Focus {
	x, y := s.PositionSouris()
	f := Focus{Cle: "page"}
	if x >= 560 && x <= 1360 && y >= 90 && y <= 150 {
		f = Focus{Saisie: true, Cle: "recherche", X: 560, Y: 90, L: 800, H: 60}
	}
	return f
}

func (s *simu) Capturer(c *Capture, x, y, l, h int) error {
	if len(c.Pix) != l*h*4 {
		c.Pix = make([]byte, l*h*4)
	}
	c.L, c.H = l, h
	sx, sy := s.PositionSouris()
	horloge := int(time.Since(s.t0).Seconds()*4) % 120
	for j := 0; j < h; j++ {
		for i := 0; i < l; i++ {
			px, py := (x+i)%1920, y+j
			r, g, b := byte(24+py/20), byte(30+py/16), byte(52+px/30)
			switch {
			case px >= 560 && px <= 1360 && py >= 90 && py <= 150:
				r, g, b = 240, 240, 244
			case py > 230 && py < 980 && px > 120 && px < 1800 && (px-120)%420 < 380 && (py-230)%260 < 214:
				k := (px-120)/420 + (py-230)/260*4
				r, g, b = byte(60+k*37%150), byte(50+k*61%140), byte(70+k*23%160)
			case py > 1030:
				r, g, b = 16, 18, 24
				if px < horloge*16 {
					r, g, b = 90, 160, 230
				}
			}
			dx, dy := px-sx, py-sy
			if dx >= 0 && dy >= 0 && dx+dy < 34 {
				r, g, b = 255, 255, 255
			}
			o := (j*l + i) * 4
			c.Pix[o], c.Pix[o+1], c.Pix[o+2] = b, g, r
		}
	}
	return nil
}
func (s *simu) MontrerCible(x, y int) { log.Println("cible", x, y) }
func (s *simu) CacherCible()          {}
func (s *simu) AdressesMAC() []string { return []string{"02:00:00:00:00:01"} }
func (s *simu) Programmes() []Programme {
	return []Programme{{"Bloc-notes", "app:Microsoft.WindowsNotepad"}, {"Spotify", "app:Spotify"}, {"VLC", `C:\Program Files\VLC\vlc.exe`}}
}
func (s *simu) ConfigGHelper() (bool, []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return true, []byte(s.ghelper)
}
func (s *simu) AuDemarrage() bool              { return s.demarre }
func (s *simu) ReglerAuDemarrage(o bool) error { s.demarre = o; return nil }
func (s *simu) OuvrirReglages(u string)        { fmt.Println("ouvrir", u) }

func fatal(m string) {
	fmt.Fprintln(os.Stderr, m)
	os.Exit(1)
}

func remplacerAncien() {}

func modeSpecial(string, int) bool { return false }
func passerParInstallation() bool  { return false }
func serviceAilleurs() bool        { return false }

func (s *simu) Protection() string         { return "" }
func (s *simu) InstallerProtection() error { return errPasGere }
func (s *simu) RetirerProtection() error   { return errPasGere }

func barreDesTaches(func()) { select {} }
