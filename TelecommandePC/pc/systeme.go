package main

import (
	"errors"
	"net/url"
	"strings"
)

type Ecran struct {
	ID        string `json:"id"`
	Nom       string `json:"nom"`
	X         int    `json:"-"`
	Y         int    `json:"-"`
	L         int    `json:"l"`
	H         int    `json:"h"`
	Principal bool   `json:"principal"`
}

type Fenetre struct {
	ID     uint64 `json:"id"`
	Titre  string `json:"titre"`
	App    string `json:"app"` // nom du programme, sert de clé pour « garder »
	Garder bool   `json:"garder"`
}

// Focus : l'élément qui recevrait le clavier.
type Focus struct {
	Saisie     bool
	Cle        string // change quand le focus passe à un autre élément
	X, Y, L, H int    // pixels de l'écran
}

type Programme struct {
	Nom    string `json:"nom"`
	Valeur string `json:"valeur"`
}

// Systeme : tout ce qui touche vraiment à l'ordinateur (Windows, ou simulation pour les tests).
type Systeme interface {
	Ecrans() []Ecran
	PlacerSouris(x, y int)
	PositionSouris() (int, int)
	BougerSouris(dx, dy int)
	BoutonSouris(bouton string, appui bool)
	Molette(dx, dy int)
	Texte(s string)
	Touches(noms []string, fois int) error
	OuvrirSite(u, titre string, e Ecran) error
	Lancer(valeur, args, titre string, e Ecran) error
	Steam() error
	Bureau()
	Fenetres() []Fenetre
	Fermer(ids []uint64)
	ForcerFermeture(ids []uint64)
	CouperEclairageNuit() (etait bool, err error)
	Alimentation(action string) error
	Verrouille() bool
	Focus() Focus
	Capturer(c *Capture, x, y, l, h int) error
	MontrerCible(x, y int)
	CacherCible()
	AdressesMAC() []string
	Programmes() []Programme
	AuDemarrage() bool
	ReglerAuDemarrage(oui bool) error
	OuvrirReglages(u string)
	Protection() string // agir sur les fenêtres protégées : "", "installee" ou "active"
	InstallerProtection() error
	RetirerProtection() error
	ConfigGHelper() (lance bool, config []byte)
}

// Capture : image BGRA, une ligne après l'autre, du haut vers le bas.
type Capture struct {
	L, H int
	Pix  []byte
}

func adresseSite(v string) (string, error) {
	if v == "" {
		return "", errors.New("indique l'adresse du site")
	}
	if !strings.Contains(v, "://") {
		if strings.HasPrefix(v, "localhost") || strings.HasPrefix(v, "192.168.") || strings.HasPrefix(v, "127.") || strings.HasPrefix(v, "10.") {
			v = "http://" + v
		} else {
			v = "https://" + v
		}
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || strings.ContainsAny(v, " \"") {
		return "", errors.New("cette adresse de site n'est pas valable")
	}
	return u.String(), nil
}

// codesTouches : noms utilisés par l'app et l'éditeur → codes virtuels Windows.
var codesTouches = map[string]uint16{
	"entree": 0x0D, "retour": 0x08, "echap": 0x1B, "tab": 0x09, "espace": 0x20, "suppr": 0x2E, "inser": 0x2D,
	"gauche": 0x25, "haut": 0x26, "droite": 0x27, "bas": 0x28, "debut": 0x24, "fin": 0x23,
	"pageprec": 0x21, "pagesuiv": 0x22, "impecran": 0x2C, "menu": 0x5D,
	"ctrl": 0x11, "alt": 0x12, "maj": 0x10, "win": 0x5B,
	"lecture": 0xB3, "suivant": 0xB0, "precedent": 0xB1, "stop": 0xB2,
	"muet": 0xAD, "volumemoins": 0xAE, "volumeplus": 0xAF,
	"navretour": 0xA6, "navavance": 0xA7, "actualiser": 0xA8,
	"f1": 0x70, "f2": 0x71, "f3": 0x72, "f4": 0x73, "f5": 0x74, "f6": 0x75, "f7": 0x76, "f8": 0x77,
	"f9": 0x78, "f10": 0x79, "f11": 0x7A, "f12": 0x7B,
	"f13": 0x7C, "f14": 0x7D, "f15": 0x7E, "f16": 0x7F, "f17": 0x80, "f18": 0x81, "f19": 0x82, "f20": 0x83,
	"f21": 0x84, "f22": 0x85, "f23": 0x86, "f24": 0x87,
}

var modificateurs = map[string]bool{"ctrl": true, "alt": true, "maj": true, "win": true}

func decouperRaccourci(v string) ([]string, error) {
	v = strings.ToLower(strings.ReplaceAll(v, " ", ""))
	if v == "" {
		return nil, errors.New("indique les touches du raccourci")
	}
	noms := strings.Split(v, "+")
	if len(noms) > 5 {
		return nil, errors.New("raccourci trop long")
	}
	for _, n := range noms {
		if _, ok := codesTouches[n]; !ok && len([]rune(n)) != 1 {
			return nil, errors.New("touche « " + n + " » inconnue")
		}
	}
	return noms, nil
}
