// Télécommande PC : programme à lancer sur l'ordinateur. L'app iPhone s'y connecte par le Wi-Fi.
package main

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/libp2p/zeroconf/v2"
)

func main() {
	discret := flag.Bool("demarrage", false, "lancé avec Windows : n'ouvre pas la fenêtre")
	console := flag.Bool("console", false, "journal dans la console, sans icône près de l'horloge (tests)")
	remplace := flag.Bool("remplace", false, "prend la place du programme déjà lancé")
	role := map[string]*bool{}
	for _, r := range []string{"service", "assistant", "installer", "desinstaller"} {
		role[r] = flag.Bool(r, false, "usage interne, voir assistant_windows.go")
	}
	parent := flag.Int("parent", 0, "usage interne")
	flag.Parse()
	for r, oui := range role {
		if *oui && modeSpecial(r, *parent) {
			return
		}
	}

	mag, err := ouvrirMagasin(dossierDonnees())
	if err != nil {
		fatal("Impossible d'ouvrir les réglages : " + err.Error())
	}
	if !*console {
		if f, err := os.OpenFile(filepath.Join(mag.dossier, "journal.txt"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			log.SetOutput(io.Writer(f))
		}
	}
	c := mag.Lire()
	page := fmt.Sprintf("http://127.0.0.1:%d/?j=%s", c.PortReglage, c.JetonLocal)
	sys := nouveauSysteme()

	// Déjà lancé ? On montre simplement sa fenêtre. Ancienne version ? On prend sa place.
	local, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", c.PortReglage))
	if err != nil {
		if n, oui := dejaLance(page); oui && n >= compilation && !*remplace {
			sys.OuvrirReglages(page)
			return
		} else if oui {
			if !*console && passerParInstallation() {
				return
			}
			remplacerAncien() // mise à jour : l'ancienne version laisse la place
			for i := 0; i < 20 && err != nil; i++ {
				time.Sleep(200 * time.Millisecond)
				local, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", c.PortReglage))
			}
		}
	} else if !*console && serviceAilleurs() {
		local.Close()
		if passerParInstallation() {
			return
		}
		local, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", c.PortReglage))
	}
	if err != nil {
		fatal(fmt.Sprintf("Le port %d est utilisé par un autre programme.", c.PortReglage))
	}
	cert, emp, err := certificat(mag.dossier)
	if err != nil {
		fatal("Impossible de créer le certificat : " + err.Error())
	}
	reseau, err := net.Listen("tcp", fmt.Sprintf(":%d", c.PortReseau))
	if err != nil {
		fatal(fmt.Sprintf("Le port %d est utilisé par un autre programme.", c.PortReseau))
	}
	s := nouveauServeur(mag, sys)
	principal := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0),
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}}
	go func() { log.Println(principal.ServeTLS(reseau, "", "")) }()
	r := &Reglages{s: s, empreinte: emp}
	go func() {
		log.Println((&http.Server{Handler: r.routes(), ReadHeaderTimeout: 10 * time.Second}).Serve(local))
	}()
	go annoncer(c)
	log.Println("prêt, port", c.PortReseau)
	if *console {
		fmt.Println("reglages:", page)
		fmt.Println("lien:", r.lien())
		select {}
	}
	if !*discret {
		sys.OuvrirReglages(page)
	}
	barreDesTaches(func() { sys.OuvrirReglages(page) }) // ne revient qu'à la fermeture
}

func dejaLance(page string) (int, bool) {
	h := http.Client{Timeout: 2 * time.Second}
	r, err := h.Get(strings.Replace(page, "/?", "/api/etat?", 1))
	if err != nil {
		return 0, false
	}
	defer r.Body.Close()
	var e struct{ Compilation int }
	_ = json.NewDecoder(r.Body).Decode(&e)
	return e.Compilation, r.StatusCode == 200
}

// annoncer publie le PC sur le réseau local (Bonjour) : le téléphone le retrouve même si la box
// lui a donné une autre adresse. Recommencé quand les adresses changent (sortie de veille, autre Wi-Fi).
func annoncer(c Config) {
	var z *zeroconf.Server
	avant := ""
	for {
		if ips := strings.Join(adressesLocales(), ","); ips != avant && ips != "" {
			if z != nil {
				z.Shutdown()
			}
			var err error
			z, err = zeroconf.Register("Telecommande-"+c.ID, "_telecopc._tcp", "local.", c.PortReseau,
				[]string{"id=" + c.ID, "nom=" + nomPC()}, nil)
			if err != nil {
				log.Println("annonce réseau :", err)
			}
			avant = ips
		}
		time.Sleep(15 * time.Second)
	}
}

// adressesLocales : adresses IPv4 privées, celle de la sortie vers Internet en premier.
func adressesLocales() []string {
	var l []string
	ajouter := func(a netip.Addr) {
		a = a.Unmap()
		if !a.Is4() || !a.IsPrivate() {
			return
		}
		for _, d := range l {
			if d == a.String() {
				return
			}
		}
		l = append(l, a.String())
	}
	if k, err := net.Dial("udp4", "192.0.2.1:9"); err == nil { // n'envoie rien, donne la bonne carte
		if u, ok := k.LocalAddr().(*net.UDPAddr); ok {
			ajouter(u.AddrPort().Addr())
		}
		k.Close()
	}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				ajouter(p.Addr())
			}
		}
	}
	return l[:min(len(l), 5)]
}

var errPasGere = errors.New("pas disponible sur ce système")
