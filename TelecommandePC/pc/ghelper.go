package main

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// G-Helper (contrôle des PC portables ASUS) n'a pas de commande pour changer de mode, mais il réserve des
// raccourcis clavier dans tout Windows : Ctrl+Maj+Alt+F16 silencieux, F17 équilibré, F18 turbo.
// Ils peuvent être changés dans son config.json, que l'on respecte.

type modeGHelper struct {
	nom     string
	numero  int // valeur de « performance_mode » chez G-Helper
	touche  int // code de la touche par défaut
	reglage string
}

var modesGHelper = map[string]modeGHelper{
	"silencieux": {"Silencieux", 2, 0x7F, "keybind_profile_2"},
	"equilibre":  {"Équilibré", 0, 0x80, "keybind_profile_0"},
	"turbo":      {"Turbo", 1, 0x81, "keybind_profile_1"},
}

func lireGHelper(config []byte) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(config, &m)
	return m
}

func entierGHelper(m map[string]any, cle string, defaut int) int {
	if v, ok := m[cle].(float64); ok {
		return int(v)
	}
	return defaut
}

func raccourciGHelper(config []byte, mode modeGHelper) ([]string, error) {
	c := lireGHelper(config)
	if entierGHelper(c, "skip_hotkeys", 0) == 1 {
		return nil, errors.New("les raccourcis de G-Helper sont désactivés (skip_hotkeys dans son config.json)")
	}
	mods := []string{"ctrl", "maj", "alt"}
	if v, ok := c["modifier_keybind_alt"].(string); ok && v != "" {
		mods = nil
		for _, p := range [][2]string{{"control", "ctrl"}, {"shift", "maj"}, {"alt", "alt"}, {"win", "win"}} {
			if strings.Contains(strings.ToLower(v), p[0]) {
				mods = append(mods, p[1])
			}
		}
	}
	code := entierGHelper(c, mode.reglage, mode.touche)
	for nom, vk := range codesTouches {
		if int(vk) == code {
			return append(mods, nom), nil
		}
	}
	if code >= '0' && code <= '9' || code >= 'A' && code <= 'Z' {
		return append(mods, strings.ToLower(string(rune(code)))), nil
	}
	return nil, errors.New("le raccourci choisi dans G-Helper pour ce mode n'est pas reconnu")
}

func (s *Serveur) modeGHelper(valeur string) error {
	mode, ok := modesGHelper[valeur]
	if !ok {
		return errors.New("mode inconnu")
	}
	lance, config := s.sys.ConfigGHelper()
	if !lance {
		return errors.New("G-Helper n'est pas lancé sur le PC")
	}
	noms, err := raccourciGHelper(config, mode)
	if err != nil {
		return err
	}
	if err := s.sys.Touches(noms, 1); err != nil {
		return err
	}
	// G-Helper écrit son mode sur le disque environ deux secondes plus tard : c'est notre confirmation.
	for i := 0; i < 12; i++ {
		_, config = s.sys.ConfigGHelper()
		if entierGHelper(lireGHelper(config), "performance_mode", -1) == mode.numero {
			s.direATous(msg{"t": "fait", "texte": "Mode " + mode.nom + " activé"})
			return nil
		}
		time.Sleep(400 * time.Millisecond)
	}
	if len(config) == 0 {
		s.direATous(msg{"t": "fait", "texte": "Mode " + mode.nom + " demandé"})
		return nil
	}
	return errors.New("G-Helper n'a pas confirmé le changement de mode. Regarde sur le PC s'il a bien changé")
}
