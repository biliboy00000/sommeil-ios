package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Blocs relevés sur de vrais PC : allumé (43 octets) et éteint (41 octets).
const nuitOui = "434201000a0201002a06e6d5b8ab062a2b0e1543420100" + "1000" + "d00a02c614b8ac9ce4e6b2e7ec0100000000"
const nuitNon = "434201000a0201002a06e7d5b8ab062a2b0e1343420100" + "d00a02c614b8ac9ce4e6b2e7ec0100000000"

func TestNuit(t *testing.T) {
	oui, _ := hex.DecodeString(nuitOui)
	non, _ := hex.DecodeString(nuitNon)
	if a, _, err := nuitAllumee(oui); err != nil || !a {
		t.Fatal("devrait être allumé", err)
	}
	if a, _, err := nuitAllumee(non); err != nil || a {
		t.Fatal("devrait être éteint", err)
	}
	r, err := eteindreNuit(oui)
	if err != nil || !bytes.Equal(r, non) {
		t.Fatalf("%x\n%x %v", r, non, err)
	}
	if r, err := eteindreNuit(non); err != nil || !bytes.Equal(r, non) {
		t.Fatal("ne doit rien changer", err)
	}
	for _, b := range [][]byte{nil, {1, 2}, oui[:20], oui[:25], bytes.Repeat([]byte{0xff}, 60)} {
		if _, err := eteindreNuit(b); err == nil {
			t.Fatalf("bloc inconnu accepté : %x", b)
		}
	}
}

func TestBoutons(t *testing.T) {
	if err := verifierBoutons(boutonsParDefaut()); err != nil {
		t.Fatal(err)
	}
	m := magasinEssai(t)
	for _, b := range boutonsParDefaut() {
		if _, err := m.Icone(b.Icone); err != nil {
			t.Error(b.Icone, err)
		}
	}
	base := func(a Action) []Bouton {
		return []Bouton{{Nom: "x", Icone: "defaut-steam", Fond: "#112233", Action: a}}
	}
	for _, a := range []Action{{Type: "inconnu"}, {Type: "site", Valeur: "javascript:alert(1)"}, {Type: "site", Valeur: "file:///c:/x"}, {Type: "programme"}, {Type: "raccourci", Valeur: "ctrl+zzz"}} {
		if verifierBoutons(base(a)) == nil {
			t.Error("accepté :", a)
		}
	}
	l := base(Action{Type: "site", Valeur: "192.168.1.5:8096"})
	if err := verifierBoutons(l); err != nil || l[0].Action.Valeur != "http://192.168.1.5:8096" {
		t.Error(l, err)
	}
	for _, n := range []string{"../config", "a/b", "", "x.png"} {
		if _, err := m.Icone(n); err == nil {
			t.Error("icône acceptée :", n)
		}
	}
}

func magasinEssai(t *testing.T) *Magasin {
	m, err := ouvrirMagasin(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestReduire(t *testing.T) {
	c := &Capture{L: 1921, H: 1081, Pix: make([]byte, 1921*1081*4)}
	for i := 0; i < len(c.Pix); i += 4 {
		c.Pix[i], c.Pix[i+1], c.Pix[i+2] = 40, 120, 200
	}
	for _, l := range []int{320, 1179, 1920, 5000} {
		im := reduire(c, l)
		r, g, b, _ := im.At(im.Rect.Dx()/2, im.Rect.Dy()-1).RGBA()
		for i, v := range []int{int(r>>8) - 200, int(g>>8) - 120, int(b>>8) - 40} {
			if v < -3 || v > 3 {
				t.Fatal("couleur faussée", l, i, v)
			}
		}
	}
}

func essaiServeur(t *testing.T) (*Serveur, *httptest.Server, func(string) *websocket.Conn) {
	s := nouveauServeur(magasinEssai(t), nouveauSysteme())
	h := httptest.NewServer(s.routes())
	t.Cleanup(h.Close)
	return s, h, func(c string) *websocket.Conn {
		w, _, err := websocket.Dial(context.Background(), h.URL+c, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + s.mag.Lire().Cle}}})
		if err != nil {
			t.Fatal(err)
		}
		w.SetReadLimit(10 << 20)
		t.Cleanup(func() { w.CloseNow() })
		return w
	}
}

func attendre(t *testing.T, w *websocket.Conn, typ string) map[string]any {
	t.Helper()
	c, fin := context.WithTimeout(context.Background(), 8*time.Second)
	defer fin()
	for {
		_, b, err := w.Read(c)
		if err != nil {
			t.Fatal("attente de", typ, err)
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		if m["t"] == typ {
			return m
		}
	}
}

func dire(t *testing.T, w *websocket.Conn, j string) {
	t.Helper()
	if err := w.Write(context.Background(), websocket.MessageText, []byte(j)); err != nil {
		t.Fatal(err)
	}
}

func TestCle(t *testing.T) {
	s, h, _ := essaiServeur(t)
	for _, c := range []string{"/ws", "/ecran"} {
		if _, r, err := websocket.Dial(context.Background(), h.URL+c, nil); err == nil || r.StatusCode != 403 {
			t.Fatal("accès sans clé")
		}
	}
	code := s.code
	r, _ := http.Post(h.URL+"/appairer", "application/json", strings.NewReader(`{"code":"`+code+`"}`))
	var m map[string]string
	_ = json.NewDecoder(r.Body).Decode(&m)
	if m["cle"] != s.mag.Lire().Cle || s.code == code {
		t.Fatal("appairage par code", m)
	}
	code = s.code
	for i := 0; i < 5; i++ {
		faux := "000000"
		if code == faux {
			faux = "000001"
		}
		_, _ = http.Post(h.URL+"/appairer", "application/json", strings.NewReader(`{"code":"`+faux+`"}`))
	}
	if s.code == code {
		t.Fatal("le code doit changer après 5 erreurs")
	}
}

func TestLiaison(t *testing.T) {
	_, _, ouvrir := essaiServeur(t)
	w := ouvrir("/ws")
	if m := attendre(t, w, "infos"); len(m["boutons"].([]any)) != 9 {
		t.Fatal(m)
	}
	dire(t, w, `{"t":"clic","x":0.5,"y":0.11}`)
	if m := attendre(t, w, "saisie"); m["actif"] != true || m["l"].(float64) < 0.4 {
		t.Fatal(m)
	}
	dire(t, w, `{"t":"clic","x":0.5,"y":0.7}`)
	if m := attendre(t, w, "saisie"); m["actif"] != false {
		t.Fatal(m)
	}
	dire(t, w, `{"t":"garder","app":"Discord.exe","garder":true}`)
	dire(t, w, `{"t":"cinema"}`)
	m := attendre(t, w, "cinema")
	if m["nuit"] != "coupe" || m["fermees"] != 1.0 || len(m["restantes"].([]any)) != 1 {
		t.Fatal(m)
	}
	dire(t, w, `{"t":"alimentation","a":"eteindre"}`)
	if m := attendre(t, w, "arret"); m["a"] != "eteindre" {
		t.Fatal(m)
	}
	dire(t, w, `{"t":"alimentation","a":"annuler"}`)
	if m := attendre(t, w, "arret"); m["a"] != "" {
		t.Fatal(m)
	}
}

func TestEcran(t *testing.T) {
	_, _, ouvrir := essaiServeur(t)
	w := ouvrir("/ecran")
	dire(t, w, `{"t":"vue","x":0.25,"y":0.25,"l":0.5,"h":0.5,"px":1179}`)
	types := map[byte]int{}
	for i := 0; i < 12; i++ {
		c, fin := context.WithTimeout(context.Background(), 5*time.Second)
		_, b, err := w.Read(c)
		fin()
		if err != nil {
			t.Fatal(err)
		}
		types[b[0]]++
		if _, err := jpeg.Decode(bytes.NewReader(b[9:])); err != nil {
			t.Fatal(err)
		}
		dire(t, w, `{"t":"recu"}`)
	}
	if types[0] == 0 || types[1] < 5 {
		t.Fatal(types)
	}
}

func BenchmarkImage1080(b *testing.B) {
	c := &Capture{}
	_ = nouveauSysteme().Capturer(c, 0, 0, 1920, 1080)
	for b.Loop() {
		im := reduire(c, 1280)
		_, _ = enJPEG(im, 72, nil)
	}
}
