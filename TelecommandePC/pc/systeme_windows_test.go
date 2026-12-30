package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// Essais sur un vrai Windows (machine de GitHub) : ils bougent la souris, tapent et ferment des fenêtres.
// À ne pas lancer sur son propre PC.
func pcEssai(t *testing.T) *pc {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("seulement sur la machine de test")
	}
	return pcUnique
}

var pcUnique = nouveauSysteme().(*pc)

func attendreFenetre(t *testing.T, titre string) uintptr {
	t.Helper()
	for i := 0; i < 60; i++ {
		if h := chercherFenetre(titre, false); h != 0 {
			return h
		}
		time.Sleep(250 * time.Millisecond)
	}
	for _, h := range toutesFenetres() {
		if v := titreFenetre(h); v != "" {
			t.Log(v, "|", classeFenetre(h), vraieFenetre(h))
		}
	}
	t.Fatal("fenêtre absente :", titre)
	return 0
}

func TestSourisEtEcran(t *testing.T) {
	p := pcEssai(t)
	e := p.Ecrans()[0]
	t.Logf("%+v verrouillé=%v mac=%v", p.Ecrans(), p.Verrouille(), p.AdressesMAC())
	for _, q := range [][2]int{{0, 0}, {123, 457}, {e.L / 2, e.H / 2}, {e.L - 1, e.H - 1}, {301, 302}} {
		p.PlacerSouris(e.X+q[0], e.Y+q[1])
		time.Sleep(30 * time.Millisecond)
		if x, y := p.PositionSouris(); x != e.X+q[0] || y != e.Y+q[1] {
			t.Errorf("voulu %v, obtenu %d,%d", q, x, y)
		}
	}
	p.BougerSouris(-15, 9)
	time.Sleep(30 * time.Millisecond)
	if x, y := p.PositionSouris(); x != e.X+286 || y != e.Y+311 {
		t.Error("déplacement relatif", x, y)
	}
	var c Capture
	if err := p.Capturer(&c, e.X, e.Y, e.L, e.H); err != nil {
		t.Fatal(err)
	}
	vues := map[uint32]bool{}
	for i := 0; i < len(c.Pix); i += 4 {
		vues[uint32(c.Pix[i])|uint32(c.Pix[i+1])<<8|uint32(c.Pix[i+2])<<16] = true
	}
	if len(vues) < 5 {
		t.Error("image vide,", len(vues), "couleurs")
	}
	d := time.Now()
	for i := 0; i < 20; i++ {
		_ = p.Capturer(&c, e.X, e.Y, e.L, e.H)
	}
	capt := time.Since(d) / 20
	d = time.Now()
	for i := 0; i < 20; i++ {
		_, _ = enJPEG(reduire(&c, 1280), 72, nil)
	}
	t.Log("capture", capt, "réduction et JPEG", time.Since(d)/20)
	b, _ := enJPEG(reduire(&c, 1280), 80, nil)
	_ = os.WriteFile(filepath.Join(os.Getenv("RUNNER_TEMP"), "capture.jpg"), b, 0o600)
}

func TestBlocNotes(t *testing.T) {
	p := pcEssai(t)
	c := exec.Command("notepad.exe")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	h := attendreFenetre(t, "notepad")
	mettreDevant(h)
	time.Sleep(1500 * time.Millisecond)
	f := p.Focus()
	t.Logf("%+v", f)
	if !f.Saisie {
		t.Error("le Bloc-notes attend le clavier")
	}
	const texte = "Été à 5 € 😀 {ok}"
	p.Texte(texte)
	time.Sleep(400 * time.Millisecond)
	_ = p.Touches([]string{"ctrl", "a"}, 1)
	time.Sleep(200 * time.Millisecond)
	_ = p.Touches([]string{"ctrl", "c"}, 1)
	time.Sleep(400 * time.Millisecond)
	b, _ := exec.Command("powershell", "-NoProfile", "-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-Clipboard").Output()
	if strings.TrimSpace(string(b)) != texte {
		t.Errorf("tapé %q, lu %q", texte, b)
	}
	ids := []uint64{}
	for _, f := range p.Fenetres() {
		t.Logf("%+v", f)
		if strings.EqualFold(f.App, "notepad.exe") {
			ids = append(ids, f.ID)
		}
	}
	if len(ids) == 0 {
		t.Fatal("Bloc-notes absent de la liste")
	}
	p.Fermer(ids)
	time.Sleep(1500 * time.Millisecond)
	reste := func() int {
		n := 0
		for _, f := range p.Fenetres() {
			if strings.EqualFold(f.App, "notepad.exe") {
				n++
			}
		}
		return n
	}
	if reste() == 0 {
		t.Log("fermé sans question (sauvegarde automatique)")
	}
	p.ForcerFermeture(ids)
	time.Sleep(time.Second)
	if reste() != 0 {
		t.Error("toujours ouvert après fermeture forcée")
	}
}

func TestNavigateur(t *testing.T) {
	p := pcEssai(t)
	f := filepath.Join(t.TempDir(), "page.html")
	_ = os.WriteFile(f, []byte(`<title>PageEssai</title><body style="margin:0;background:#fff"><input id=a style="position:absolute;left:100px;top:100px;width:400px;height:60px"><div contenteditable style="position:absolute;left:100px;top:300px;width:400px;height:80px;background:#eee">texte</div><button style="position:absolute;left:600px;top:100px;width:120px;height:60px">Bouton</button>`), 0o600)
	profil := t.TempDir()
	c := exec.Command(`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`, "--no-first-run", "--user-data-dir="+profil, "--app=file:///"+filepath.ToSlash(f), "--window-position=0,0", "--window-size=1000,700")
	if err := c.Start(); err != nil {
		t.Skip("Edge absent :", err)
	}
	defer func() { _ = exec.Command("taskkill", "/f", "/im", "msedge.exe").Run(); time.Sleep(time.Second) }()
	h := attendreFenetre(t, "PageEssai")
	mettreDevant(h)
	time.Sleep(3 * time.Second)
	s := nouveauServeur(magasinEssai(t), p)
	e := p.Ecrans()[0]
	for _, q := range []struct {
		nom  string
		x, y int
		oui  bool
	}{{"champ", 250, 165, true}, {"vide", 800, 500, false}, {"zone modifiable", 250, 370, true}, {"bouton", 660, 165, false}, {"champ encore", 250, 165, true}} {
		tel := &Telephone{envoi: make(chan []byte, 9), enfonces: map[string]bool{}}
		x, y := float64(q.x)/float64(e.L-1), float64(q.y)/float64(e.H-1)
		_ = s.executer(tel, Commande{T: "clic", X: &x, Y: &y})
		select {
		case b := <-tel.envoi:
			t.Log(q.nom, string(b))
			if strings.Contains(string(b), `"actif":true`) != q.oui {
				t.Errorf("%s : %s focus=%+v", q.nom, b, p.Focus())
				rep := make(chan string, 1)
				p.accesUIA.essai <- func(a *objetCOM) {
					var el *objetCOM
					a.appel(8, uintptr(unsafe.Pointer(&el)))
					s := ""
					for id := uintptr(30000); id < 30170; id++ {
						if v := el.lire(id); v.VT == 11 && uint16(v.V) != 0 || v.VT == 3 && v.V != 0 {
							s += fmt.Sprintf(" %d=%d", id, int32(v.V))
						} else if v.VT == 8 {
							s += fmt.Sprintf(" %d=%q", id, el.chaine(id))
						}
					}
					rep <- s
				}
				t.Log(<-rep)
			}
		case <-time.After(8 * time.Second):
			t.Error(q.nom, "sans réponse")
		}
	}
	var cap Capture
	_ = p.Capturer(&cap, e.X, e.Y, e.L, e.H)
	b, _ := enJPEG(reduire(&cap, 1280), 80, nil)
	_ = os.WriteFile(filepath.Join(os.Getenv("RUNNER_TEMP"), "navigateur.jpg"), b, 0o600)
}

func TestNuitRegistre(t *testing.T) {
	p := pcEssai(t)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, cleNuit, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	b := []byte{}
	for i := 0; i < len(nuitOui); i += 2 {
		var v byte
		for _, c := range nuitOui[i : i+2] {
			v = v<<4 | byte(strings.IndexRune("0123456789abcdef", c))
		}
		b = append(b, v)
	}
	_ = k.SetBinaryValue("Data", b)
	if e, err := p.CouperEclairageNuit(); !e || err != nil {
		t.Fatal(e, err)
	}
	if e, err := p.CouperEclairageNuit(); e || err != nil {
		t.Fatal(e, err)
	}
}

func TestReste(t *testing.T) {
	p := pcEssai(t)
	l := p.Programmes()
	t.Log(len(l), "programmes", l[:min(4, len(l))])
	if len(l) == 0 {
		t.Error("aucun programme trouvé")
	}
	if err := p.ReglerAuDemarrage(true); err != nil || !p.AuDemarrage() {
		t.Error("démarrage", err)
	}
	if err := p.ReglerAuDemarrage(false); err != nil || p.AuDemarrage() {
		t.Error("démarrage", err)
	}
	p.MontrerCible(300, 300)
	time.Sleep(400 * time.Millisecond)
	var c Capture
	_ = p.Capturer(&c, 210, 210, 180, 180)
	rouge := 0
	for i := 0; i < len(c.Pix); i += 4 {
		if c.Pix[i+2] > 200 && c.Pix[i] < 80 {
			rouge++
		}
	}
	if rouge < 3000 {
		t.Error("repère de calibration invisible,", rouge)
	}
	p.CacherCible()
}

// Un programme qui réserve Ctrl+Maj+Alt+F16 et F18, comme G-Helper, doit bien les recevoir.
func TestRaccourcisGlobaux(t *testing.T) {
	p := pcEssai(t)
	recu, pret := make(chan uintptr, 4), make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		ok := true
		for _, vk := range []uintptr{0x7F, 0x81} {
			r, _, _ := user32.NewProc("RegisterHotKey").Call(0, vk, 0x1|0x2|0x4, vk)
			ok = ok && r != 0
		}
		pret <- ok
		var m struct {
			H    uintptr
			M    uint32
			W, L uintptr
			_    [24]byte
		}
		for {
			if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
				return
			}
			if m.M == 0x312 {
				recu <- m.W
			}
		}
	}()
	if !<-pret {
		t.Fatal("réservation impossible")
	}
	for mode, vk := range map[string]uintptr{"silencieux": 0x7F, "turbo": 0x81} {
		noms, err := raccourciGHelper(nil, modesGHelper[mode])
		if err != nil {
			t.Fatal(err)
		}
		_ = p.Touches(noms, 1)
		select {
		case v := <-recu:
			if v != vk {
				t.Error(mode, v)
			}
		case <-time.After(3 * time.Second):
			t.Error(mode, "raccourci non reçu")
		}
	}
	if l, _ := p.ConfigGHelper(); l {
		t.Error("G-Helper n'est pas là")
	}
}
