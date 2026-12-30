# Télécommande PC

Piloter le PC depuis l'iPhone, sur le Wi-Fi de la maison. Deux morceaux :

- `ios/` : l'app iPhone (SwiftUI, iOS 17 et plus), à installer avec Sideloadly.
- `pc/` : `TelecommandePC.exe`, le programme Windows. Il exécute les commandes et sert à modifier les boutons.

Le mode d'emploi pour installer est dans [INSTALLATION.md](INSTALLATION.md).

## Comment ça communique

- Liaison WebSocket chiffrée (TLS), port 8775. Le PC a un certificat fait maison ; son empreinte et la
  clé d'accès sont dans le QR code. L'app refuse tout autre certificat, le PC refuse toute autre clé.
- Le PC s'annonce par Bonjour (`_telecopc._tcp`) : l'app le retrouve si la box change son adresse.
- La fenêtre du PC est une page locale (port 8776), accessible depuis ce PC seulement et protégée par un jeton.
- Réglages et icônes : `%APPDATA%\TelecommandePC`. Le téléphone ne peut lancer que les boutons définis sur le PC.

## Où regarder

| Besoin | Fichier |
|---|---|
| Commandes échangées, clavier automatique, mode cinéma | `pc/serveur.go` |
| Souris, clavier, fenêtres, éclairage nocturne (Windows) | `pc/systeme_windows.go` |
| Repérer un champ de texte actif | `pc/uia_windows.go` |
| Image de l'écran | `pc/capture_windows.go`, `pc/image.go` |
| Éditeur de boutons | `pc/editeur.html` |
| Visée façon Wiimote et calibration | `ios/App/Visee.swift` |
| Écran du PC sur le téléphone | `ios/App/OrdinateurVue.swift` |

## Compiler et tester

GitHub compile et teste à chaque changement (`.github/workflows/telecommande-pc.yml`) : le programme sur
un vrai Windows, l'app dans le simulateur iPhone reliée à un PC simulé.

```bash
cd pc && go test . && go run . -console      # hors de Windows : PC simulé, aucune action réelle
GOOS=windows go build -ldflags "-H windowsgui -s -w" -o TelecommandePC.exe .
```
