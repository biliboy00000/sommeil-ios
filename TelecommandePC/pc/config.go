package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Action : ce que fait un bouton.
//
//	alimentation, bureau, cinema, pointeur, ordinateur : fonctions intégrées
//	steam      : Steam en mode Big Picture
//	site       : ouvre Valeur dans le navigateur
//	programme  : lance Valeur (chemin, raccourci .lnk ou « app:<AppID> ») avec Args
//	ghelper    : mode de performance Valeur (silencieux, equilibre, turbo) de G-Helper
//	raccourci  : touches de Valeur, par exemple « ctrl+maj+echap »
type Action struct {
	Type   string `json:"type"`
	Valeur string `json:"valeur,omitempty"`
	Args   string `json:"args,omitempty"`
}

type Bouton struct {
	ID     string `json:"id"`
	Nom    string `json:"nom"`
	Icone  string `json:"icone"` // nom du fichier image (empreinte), voir icones.go
	Fond   string `json:"fond"`  // couleur #RRGGBB
	Action Action `json:"action"`
}

type Config struct {
	ID          string   `json:"id"`          // identifie ce PC, même si son adresse change
	Cle         string   `json:"cle"`         // clé d'accès donnée au téléphone par le QR code
	JetonLocal  string   `json:"jeton_local"` // protège la page de réglages locale
	Ecran       string   `json:"ecran"`       // écran piloté (nom Windows), vide = principal
	Garder      []string `json:"garder"`      // apps que le mode cinéma ne ferme pas
	Boutons     []Bouton `json:"boutons"`
	PortReseau  int      `json:"port"`
	PortReglage int      `json:"port_reglages"`
	Etape       int      `json:"etape"` // nouveautés déjà ajoutées aux boutons existants
}

type Magasin struct {
	mu      sync.RWMutex
	dossier string
	c       Config
}

func alea(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func dossierDonnees() string {
	if d := os.Getenv("TELECOMMANDE_DOSSIER"); d != "" {
		return d
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "TelecommandePC")
}

func ouvrirMagasin(dossier string) (*Magasin, error) {
	if err := os.MkdirAll(filepath.Join(dossier, "icones"), 0o700); err != nil {
		return nil, err
	}
	m := &Magasin{dossier: dossier}
	brut, err := os.ReadFile(m.chemin())
	if err == nil {
		if err := json.Unmarshal(brut, &m.c); err != nil {
			// fichier abîmé : on le met de côté au lieu de l'écraser
			_ = os.Rename(m.chemin(), m.chemin()+".abime")
			m.c = Config{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if m.c.ID == "" {
		m.c.ID = alea(6)
	}
	if m.c.Cle == "" {
		m.c.Cle = alea(24)
	}
	if m.c.JetonLocal == "" {
		m.c.JetonLocal = alea(18)
	}
	if m.c.PortReseau == 0 {
		m.c.PortReseau = 8775
	}
	if m.c.PortReglage == 0 {
		m.c.PortReglage = 8776
	}
	if m.c.Boutons == nil {
		m.c.Boutons = boutonsParDefaut()
	} else if m.c.Etape < 1 {
		// Boutons déjà personnalisés : on ajoute seulement les nouveaux, à la fin.
		m.c.Boutons = append(m.c.Boutons, boutonsGHelper()...)
	}
	m.c.Etape = 1
	return m, m.ecrire()
}

func (m *Magasin) chemin() string { return filepath.Join(m.dossier, "config.json") }

// ecrire enregistre par remplacement, pour ne jamais laisser un fichier à moitié écrit.
func (m *Magasin) ecrire() error {
	brut, err := json.MarshalIndent(m.c, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.chemin() + ".tmp"
	if err := os.WriteFile(tmp, brut, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.chemin())
}

func (m *Magasin) Lire() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	c := m.c
	c.Boutons = append([]Bouton{}, m.c.Boutons...)
	c.Garder = append([]string{}, m.c.Garder...)
	return c
}

func (m *Magasin) Changer(f func(*Config)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f(&m.c)
	return m.ecrire()
}

func boutonsGHelper() []Bouton {
	return []Bouton{
		{ID: "silencieux", Nom: "Silencieux", Icone: "defaut-silencieux", Fond: "#1E2128", Action: Action{Type: "ghelper", Valeur: "silencieux"}},
		{ID: "turbo", Nom: "Turbo", Icone: "defaut-turbo", Fond: "#1E2128", Action: Action{Type: "ghelper", Valeur: "turbo"}},
	}
}

func boutonsParDefaut() []Bouton {
	const sombre = "#1E2128"
	b := func(id, nom, icone, fond, typ, val string) Bouton {
		return Bouton{ID: id, Nom: nom, Icone: "defaut-" + icone, Fond: fond, Action: Action{Type: typ, Valeur: val}}
	}
	return append([]Bouton{
		b("alimentation", "Éteindre", "alimentation", sombre, "alimentation", ""),
		b("jellyfin", "Jellyfin", "jellyfin", sombre, "site", "http://localhost:8096"),
		b("youtube", "YouTube", "youtube", sombre, "site", "https://www.youtube.com"),
		b("netflix", "Netflix", "netflix", sombre, "site", "https://www.netflix.com"),
		b("steam", "Steam", "steam", sombre, "steam", ""),
		b("bureau", "Bureau", "bureau", sombre, "bureau", ""),
		b("cinema", "Cinéma", "cinema", sombre, "cinema", ""),
		b("pointeur", "Curseur", "pointeur", sombre, "pointeur", ""),
		b("ordinateur", "Ordinateur", "ordinateur", sombre, "ordinateur", ""),
	}, boutonsGHelper()...)
}

var typesAction = map[string]bool{"alimentation": true, "bureau": true, "cinema": true, "pointeur": true,
	"ordinateur": true, "steam": true, "site": true, "programme": true, "raccourci": true, "ghelper": true}

// verifierBoutons refuse une liste que l'app iPhone ne saurait pas afficher.
func verifierBoutons(l []Bouton) error {
	if len(l) == 0 {
		return errors.New("il faut au moins un bouton")
	}
	if len(l) > 48 {
		return errors.New("48 boutons au maximum")
	}
	vus := map[string]bool{}
	for i := range l {
		b := &l[i]
		b.Nom = strings.TrimSpace(b.Nom)
		if b.ID == "" {
			b.ID = alea(6)
		}
		if vus[b.ID] {
			return errors.New("deux boutons ont le même identifiant")
		}
		vus[b.ID] = true
		if b.Nom == "" {
			return errors.New("un bouton n'a pas de nom")
		}
		if len([]rune(b.Nom)) > 24 {
			return errors.New("« " + b.Nom + " » : 24 lettres au maximum")
		}
		if !typesAction[b.Action.Type] {
			return errors.New("« " + b.Nom + " » : action inconnue")
		}
		if len(b.Fond) != 7 || b.Fond[0] != '#' {
			return errors.New("« " + b.Nom + " » : couleur incorrecte")
		}
		if _, err := hex.DecodeString(b.Fond[1:]); err != nil {
			return errors.New("« " + b.Nom + " » : couleur incorrecte")
		}
		if !nomIconeCorrect(b.Icone) {
			return errors.New("« " + b.Nom + " » : icône incorrecte")
		}
		b.Action.Valeur = strings.TrimSpace(b.Action.Valeur)
		switch b.Action.Type {
		case "site":
			u, err := adresseSite(b.Action.Valeur)
			if err != nil {
				return errors.New("« " + b.Nom + " » : " + err.Error())
			}
			b.Action.Valeur = u
		case "programme":
			if b.Action.Valeur == "" {
				return errors.New("« " + b.Nom + " » : choisis un programme")
			}
		case "ghelper":
			if _, ok := modesGHelper[b.Action.Valeur]; !ok {
				return errors.New("« " + b.Nom + " » : choisis un mode de G-Helper")
			}
		case "raccourci":
			if _, err := decouperRaccourci(b.Action.Valeur); err != nil {
				return errors.New("« " + b.Nom + " » : " + err.Error())
			}
		}
	}
	return nil
}

// certificat : certificat auto-signé gardé sur le disque. Le téléphone en vérifie l'empreinte
// (transmise par le QR code), ce qui chiffre la liaison sans autorité extérieure.
func certificat(dossier string) (tls.Certificate, string, error) {
	fc, fk := filepath.Join(dossier, "certificat.pem"), filepath.Join(dossier, "certificat.cle")
	cert, err := tls.LoadX509KeyPair(fc, fk)
	if err != nil {
		cle, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return cert, "", err
		}
		serie, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 100))
		mod := &x509.Certificate{
			SerialNumber: serie, Subject: pkix.Name{CommonName: "Telecommande PC"}, DNSNames: []string{"telecommande.local"},
			NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(20, 0, 0),
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
		der, err := x509.CreateCertificate(rand.Reader, mod, mod, &cle.PublicKey, cle)
		if err != nil {
			return cert, "", err
		}
		derCle, err := x509.MarshalPKCS8PrivateKey(cle)
		if err != nil {
			return cert, "", err
		}
		pc := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
		pk := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: derCle})
		if err := os.WriteFile(fc, pc, 0o600); err != nil {
			return cert, "", err
		}
		if err := os.WriteFile(fk, pk, 0o600); err != nil {
			return cert, "", err
		}
		if cert, err = tls.X509KeyPair(pc, pk); err != nil {
			return cert, "", err
		}
	}
	h := sha256.Sum256(cert.Certificate[0])
	return cert, base64.RawURLEncoding.EncodeToString(h[:]), nil
}
