//go:build !windows

package main

// Seulement avec le PC simulé : ces essais cliquent, ferment les apps et demandent l'extinction.

import (
	"bytes"
	"context"
	"encoding/json"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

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
	if m := attendre(t, w, "infos"); len(m["boutons"].([]any)) != 11 {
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

func TestGHelper(t *testing.T) {
	_, _, ouvrir := essaiServeur(t)
	w := ouvrir("/ws")
	for id, texte := range map[string]string{"turbo": "Mode Turbo activé", "silencieux": "Mode Silencieux activé"} {
		dire(t, w, `{"t":"appuyer","id":"`+id+`"}`)
		if m := attendre(t, w, "fait"); m["texte"] != texte {
			t.Fatal(m)
		}
	}
}
