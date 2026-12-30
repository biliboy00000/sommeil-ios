package main

import (
	"bytes"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"rsc.io/qr"
)

//go:embed app.ico
var iconeApp []byte

//go:embed editeur.html
var pageBrute []byte

//go:embed bibliotheque.json
var bibliotheque []byte

var pageEditeur = bytes.Replace(pageBrute, []byte("/*BIBLIOTHEQUE*/[]"), bibliotheque, 1)

// Reglages : la fenêtre du PC (éditeur de boutons, liaison du téléphone). Accessible seulement depuis
// cet ordinateur, et seulement avec le jeton : un site web ouvert dans le navigateur ne peut pas s'en servir.
type Reglages struct {
	s         *Serveur
	empreinte string
}

func (r *Reglages) lien() string {
	c := r.s.mag.Lire()
	q := url.Values{"h": {strings.Join(adressesLocales(), ",")}, "p": {fmt.Sprint(c.PortReseau)}, "k": {c.Cle},
		"e": {r.empreinte}, "id": {c.ID}, "nom": {nomPC()}}
	return "telecommandepc://relier?" + q.Encode()
}

func (r *Reglages) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(pageEditeur)
	})
	mux.HandleFunc("GET /app.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Write(iconeApp)
	})
	mux.HandleFunc("GET /api/etat", func(w http.ResponseWriter, _ *http.Request) {
		c := r.s.mag.Lire()
		r.s.mu.Lock()
		code := r.s.code
		r.s.mu.Unlock()
		repondre(w, msg{"compilation": compilation, "nom": nomPC(), "boutons": c.Boutons, "garder": c.Garder, "code": code, "ecrans": r.s.sys.Ecrans(),
			"ecran": r.s.ecranChoisi().ID, "telephones": r.s.nbTelephones(), "demarrage": r.s.sys.AuDemarrage(), "protection": r.s.sys.Protection(),
			"adresses": adressesLocales()})
	})
	mux.HandleFunc("GET /api/qr.png", func(w http.ResponseWriter, _ *http.Request) {
		k, err := qr.Encode(r.lien(), qr.L)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		k.Scale = 6
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(k.PNG())
	})
	mux.HandleFunc("GET /api/icone/{nom}", func(w http.ResponseWriter, q *http.Request) {
		b, err := r.s.mag.Icone(q.PathValue("nom"))
		if err != nil {
			http.NotFound(w, q)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(b)
	})
	mux.HandleFunc("POST /api/icone", func(w http.ResponseWriter, q *http.Request) {
		b, err := io.ReadAll(http.MaxBytesReader(w, q.Body, 1_000_000))
		if err != nil {
			echec(w, err)
			return
		}
		nom, err := r.s.mag.AjouterIcone(b)
		if err != nil {
			echec(w, err)
			return
		}
		repondre(w, msg{"icone": nom})
	})
	mux.HandleFunc("POST /api/boutons", func(w http.ResponseWriter, q *http.Request) {
		var l []Bouton
		if !lireJSON(w, q, &l) {
			return
		}
		if err := verifierBoutons(l); err != nil {
			echec(w, err)
			return
		}
		if err := r.s.mag.Changer(func(c *Config) { c.Boutons = l }); err != nil {
			echec(w, err)
			return
		}
		r.s.direATous(r.s.infos())
		repondre(w, msg{"boutons": l})
	})
	mux.HandleFunc("POST /api/defaut", func(w http.ResponseWriter, _ *http.Request) {
		if err := r.s.mag.Changer(func(c *Config) { c.Boutons = boutonsParDefaut() }); err != nil {
			echec(w, err)
			return
		}
		r.s.direATous(r.s.infos())
		repondre(w, msg{"boutons": r.s.mag.Lire().Boutons})
	})
	mux.HandleFunc("POST /api/tester", func(w http.ResponseWriter, q *http.Request) {
		var b Bouton
		if !lireJSON(w, q, &b) {
			return
		}
		l := []Bouton{b}
		if err := verifierBoutons(l); err != nil {
			echec(w, err)
			return
		}
		if err := r.s.agir(l[0]); err != nil {
			echec(w, err)
			return
		}
		repondre(w, msg{})
	})
	mux.HandleFunc("GET /api/programmes", func(w http.ResponseWriter, _ *http.Request) { repondre(w, r.s.sys.Programmes()) })
	mux.HandleFunc("GET /api/jellyfin", func(w http.ResponseWriter, _ *http.Request) { repondre(w, chercherJellyfin()) })
	mux.HandleFunc("POST /api/reglages", func(w http.ResponseWriter, q *http.Request) {
		var d struct {
			Demarrage *bool     `json:"demarrage"`
			Ecran     *string   `json:"ecran"`
			Garder    *[]string `json:"garder"`
		}
		if !lireJSON(w, q, &d) {
			return
		}
		if d.Demarrage != nil {
			if err := r.s.sys.ReglerAuDemarrage(*d.Demarrage); err != nil {
				echec(w, err)
				return
			}
		}
		err := r.s.mag.Changer(func(c *Config) {
			if d.Ecran != nil {
				c.Ecran = *d.Ecran
			}
			if d.Garder != nil {
				c.Garder = *d.Garder
			}
		})
		if err != nil {
			echec(w, err)
			return
		}
		r.s.direATous(r.s.infos())
		repondre(w, msg{})
	})
	mux.HandleFunc("POST /api/protection", func(w http.ResponseWriter, q *http.Request) {
		var d struct {
			Active bool `json:"active"`
		}
		if !lireJSON(w, q, &d) {
			return
		}
		agir := r.s.sys.RetirerProtection
		if d.Active {
			agir = r.s.sys.InstallerProtection
		}
		if err := agir(); err != nil {
			echec(w, err)
			return
		}
		repondre(w, msg{})
	})
	mux.HandleFunc("POST /api/nouvelle-cle", func(w http.ResponseWriter, _ *http.Request) {
		if err := r.s.mag.Changer(func(c *Config) { c.Cle = alea(24) }); err != nil {
			echec(w, err)
			return
		}
		r.s.mu.Lock()
		for t := range r.s.tels {
			go t.ws.CloseNow()
		}
		r.s.mu.Unlock()
		repondre(w, msg{})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		c := r.s.mag.Lire()
		if q.Host != fmt.Sprintf("127.0.0.1:%d", c.PortReglage) {
			http.Error(w, "refusé", http.StatusForbidden)
			return
		}
		j := q.URL.Query().Get("j")
		if j == "" {
			j = q.Header.Get("X-Jeton")
		}
		if subtle.ConstantTimeCompare([]byte(j), []byte(c.JetonLocal)) != 1 {
			http.Error(w, "Ouvre cette fenêtre depuis l'icône Télécommande près de l'horloge.", http.StatusForbidden)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		mux.ServeHTTP(w, q)
	})
}

func repondre(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func echec(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(msg{"erreur": err.Error()})
}

func lireJSON(w http.ResponseWriter, q *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1_000_000)).Decode(v); err != nil {
		echec(w, err)
		return false
	}
	return true
}

type serveurJellyfin struct {
	Nom     string `json:"nom"`
	Adresse string `json:"adresse"`
}

// chercherJellyfin : découverte officielle de Jellyfin (UDP 7359), puis le port habituel de ce PC.
func chercherJellyfin() []serveurJellyfin {
	l := []serveurJellyfin{}
	vus := map[string]bool{}
	k, err := net.ListenUDP("udp4", nil)
	if err == nil {
		defer k.Close()
		q := []byte("Who is JellyfinServer?")
		for _, d := range []string{"255.255.255.255", "127.0.0.1"} {
			_, _ = k.WriteToUDP(q, &net.UDPAddr{IP: net.ParseIP(d), Port: 7359})
		}
		_ = k.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		b := make([]byte, 4096)
		for {
			n, _, err := k.ReadFromUDP(b)
			if err != nil {
				break
			}
			var r struct{ Address, Name string }
			if json.Unmarshal(b[:n], &r) == nil && !vus[r.Address] {
				if a, err := adresseSite(r.Address); err == nil {
					vus[r.Address] = true
					l = append(l, serveurJellyfin{r.Name, a})
				}
			}
		}
	}
	if len(l) == 0 {
		h := http.Client{Timeout: time.Second}
		if r, err := h.Get("http://localhost:8096/System/Info/Public"); err == nil {
			r.Body.Close()
			if r.StatusCode == 200 {
				l = append(l, serveurJellyfin{"Ce PC", "http://localhost:8096"})
			}
		}
	}
	return l
}
