package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

//go:embed icones/*.png
var iconesFournies embed.FS

// nomIconeCorrect : « defaut-xxx » (fournie) ou une empreinte (créée dans l'éditeur). Rien d'autre,
// pour qu'un nom ne puisse pas désigner un autre fichier du disque.
func nomIconeCorrect(n string) bool {
	if len(n) == 0 || len(n) > 64 {
		return false
	}
	for _, r := range n {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

func (m *Magasin) Icone(nom string) ([]byte, error) {
	if !nomIconeCorrect(nom) {
		return nil, errors.New("icône inconnue")
	}
	if reste, ok := strings.CutPrefix(nom, "defaut-"); ok {
		return iconesFournies.ReadFile("icones/" + reste + ".png")
	}
	return os.ReadFile(filepath.Join(m.dossier, "icones", nom+".png"))
}

func (m *Magasin) AjouterIcone(brut []byte) (string, error) {
	if len(brut) > 1_000_000 {
		return "", errors.New("image trop lourde")
	}
	c, err := png.DecodeConfig(bytes.NewReader(brut))
	if err != nil || c.Width > 512 || c.Height > 512 {
		return "", errors.New("image incorrecte")
	}
	h := sha256.Sum256(brut)
	nom := hex.EncodeToString(h[:12])
	return nom, os.WriteFile(filepath.Join(m.dossier, "icones", nom+".png"), brut, 0o600)
}
