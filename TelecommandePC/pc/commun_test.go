package main

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Blocs écrits d'après le format connu : allumé (deux octets de plus) et éteint.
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

func TestRaccourciGHelper(t *testing.T) {
	for _, q := range [][3]string{
		{"", "silencieux", "ctrl+maj+alt+f16"}, {"{}", "turbo", "ctrl+maj+alt+f18"},
		{`{"keybind_profile_1":84,"modifier_keybind_alt":"win-shift"}`, "turbo", "maj+win+t"},
		{`{"skip_hotkeys":1}`, "turbo", ""},
	} {
		r, err := raccourciGHelper([]byte(q[0]), modesGHelper[q[1]])
		if strings.Join(r, "+") != q[2] || (err != nil) != (q[2] == "") {
			t.Error(q, r, err)
		}
	}
}

// Les boutons déjà personnalisés sont gardés, les nouveaux s'ajoutent une seule fois.
func TestAjoutAuxBoutonsExistants(t *testing.T) {
	d := t.TempDir()
	_ = os.WriteFile(filepath.Join(d, "config.json"), []byte(`{"id":"a","cle":"b","boutons":[{"id":"x","nom":"Perso","icone":"defaut-steam","fond":"#112233","action":{"type":"steam"}}]}`), 0o600)
	m, err := ouvrirMagasin(d)
	if err != nil {
		t.Fatal(err)
	}
	if l := m.Lire().Boutons; len(l) != 3 || l[0].Nom != "Perso" || m.Lire().Cle != "b" {
		t.Fatal(l)
	}
	_ = m.Changer(func(c *Config) { c.Boutons = c.Boutons[:1] })
	if m, _ = ouvrirMagasin(d); len(m.Lire().Boutons) != 1 {
		t.Fatal("bouton supprimé revenu")
	}
}
