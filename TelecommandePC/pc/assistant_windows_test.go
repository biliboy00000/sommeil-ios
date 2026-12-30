package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Essai complet, avec le vrai service : modifie la machine, ne tourne donc que sur GitHub Actions.
func TestFenetresProtegees(t *testing.T) {
	if os.Getenv("ESSAI_SERVICE") == "" {
		t.Skip("seulement sur GitHub Actions")
	}
	dire := func(nom string, args ...string) string {
		b, err := exec.Command(nom, args...).CombinedOutput()
		t.Logf("%s %s\n%s %v", nom, strings.Join(args, " "), b, err)
		return string(b)
	}
	dossierLog := filepath.Dir(cheminInstalle())
	defer func() {
		for _, f := range []string{filepath.Join(dossierLog, "service.txt"), filepath.Join(dossierLog, "assistant.txt"), filepath.Join(os.Getenv("APPDATA"), "TelecommandePC", "journal.txt")} {
			b, _ := os.ReadFile(f)
			t.Logf("%s :\n%s", f, b)
		}
	}()
	dire("query", "session")
	const cle = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`
	dire("reg", "query", cle)
	dire("reg", "add", cle, "/v", "ConsentPromptBehaviorAdmin", "/t", "REG_DWORD", "/d", "2", "/f")
	dire("reg", "add", cle, "/v", "PromptOnSecureDesktop", "/t", "REG_DWORD", "/d", "1", "/f")

	ici, _ := filepath.Abs("TelecommandePC.exe")
	if b, err := exec.Command(ici, "-installer").CombinedOutput(); err != nil {
		t.Fatalf("installation : %v %s", err, b)
	}
	defer dire(ici, "-desinstaller")
	if !serviceInstalle() {
		t.Fatal("service absent")
	}
	if err := lancerInstalle("-demarrage"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * time.Second)
	dire("tasklist", "/v", "/fi", "imagename eq TelecommandePC.exe")
	var c Config
	b, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "TelecommandePC", "config.json"))
	if err != nil || json.Unmarshal(b, &c) != nil {
		t.Fatal("réglages illisibles")
	}
	etat := func() string {
		r, err := http.Get("http://127.0.0.1:8776/api/etat?j=" + c.JetonLocal)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var e struct{ Protection string }
		_ = json.NewDecoder(r.Body).Decode(&e)
		return e.Protection
	}
	for i := 0; i < 10 && etat() != "active"; i++ {
		time.Sleep(time.Second)
	}
	if e := etat(); e != "active" {
		t.Fatal("assistant non relié :", e)
	}

	ctx, fin := context.WithTimeout(context.Background(), 2*time.Minute)
	defer fin()
	h := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	relier := func(chemin string) *websocket.Conn {
		k, _, err := websocket.Dial(ctx, "wss://127.0.0.1:8775"+chemin, &websocket.DialOptions{HTTPClient: h, HTTPHeader: http.Header{"Authorization": {"Bearer " + c.Cle}}})
		if err != nil {
			t.Fatal(err)
		}
		k.SetReadLimit(16 << 20)
		return k
	}
	tel := relier("/ws")
	defer tel.CloseNow()
	go func() {
		for {
			if _, _, err := tel.Read(ctx); err != nil {
				return
			}
		}
	}()
	envoyer := func(m msg) {
		b, _ := json.Marshal(m)
		if err := tel.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatal(err)
		}
	}
	photo := func(nom string) {
		k := relier("/ecran")
		defer k.CloseNow()
		typ, b, err := k.Read(ctx)
		if err != nil || typ != websocket.MessageBinary || len(b) < 10 {
			t.Errorf("%s : pas d'image (%v) %.80s", nom, err, b)
			return
		}
		_ = os.WriteFile(filepath.Join(os.Getenv("RUNNER_TEMP"), nom+".jpg"), b[9:], 0o600)
	}

	// Bureau ordinaire
	envoyer(msg{"t": "viser", "x": 0.25, "y": 0.5})
	time.Sleep(300 * time.Millisecond)
	p := &pc{}
	x, y := p.PositionSouris()
	e := p.Ecrans()[0]
	if abs(x-e.L/4) > 3 || abs(y-e.H/2) > 3 {
		t.Errorf("souris en %d,%d sur %dx%d", x, y, e.L, e.H)
	}

	// Demande « Oui / Non » de l'administrateur, lancée par un programme ordinaire
	preuve := filepath.Join(os.Getenv("PUBLIC"), "oui.txt")
	script := filepath.Join(os.Getenv("PUBLIC"), "demande.ps1")
	_ = os.WriteFile(script, []byte(`whoami /groups | Out-File "$env:PUBLIC\droits.txt"; Start-Process cmd.exe -ArgumentList '/c echo oui> "`+preuve+`"' -Verb RunAs`), 0o644)
	dire("schtasks", "/create", "/f", "/tn", "demande", "/sc", "once", "/st", "00:00", "/rl", "LIMITED", "/it", "/tr", `powershell -NoProfile -ExecutionPolicy Bypass -File "`+script+`"`)
	dire("schtasks", "/run", "/tn", "demande")
	protege := false
	for i := 0; i < 40 && !protege; i++ {
		time.Sleep(250 * time.Millisecond)
		protege = p.Verrouille()
	}
	time.Sleep(2 * time.Second)
	t.Log("bureau protégé affiché :", protege)
	dire("tasklist", "/fi", "imagename eq consent.exe")
	photo("demande-windows")
	if _, err := os.Stat(preuve); err == nil {
		t.Error("accepté tout seul : l'essai ne prouve rien")
	}
	envoyer(msg{"t": "touche", "k": []string{"alt", "y"}})
	time.Sleep(3 * time.Second)
	if _, err := os.Stat(preuve); err != nil {
		t.Error("la demande n'a pas été acceptée")
	}
	photo("apres-demande")

	// Écran de connexion
	envoyer(msg{"t": "alimentation", "a": "verrouiller"})
	time.Sleep(5 * time.Second)
	t.Log("verrouillé :", p.Verrouille())
	photo("ecran-de-connexion")
	dire("cmd", "/c", "type", filepath.Join(os.Getenv("PUBLIC"), "droits.txt"))
}

func abs(v int) int { return max(v, -v) }
