# Installer la télécommande

## 1. Sur le PC

1. Crée un dossier qui restera en place, par exemple `Documents\Telecommande`, et mets-y `TelecommandePC.exe` (sorti du .zip).
2. Double-clique dessus. Windows peut afficher « Windows a protégé votre ordinateur », car le programme n'est
   pas signé par un éditeur connu : **Informations complémentaires**, puis **Exécuter quand même**.
3. Le pare-feu demande l'accès au réseau : coche **Réseaux privés** et accepte.
4. Une fenêtre s'ouvre avec un QR code. Dans **Réglages**, coche **Lancer avec Windows**.
5. Dans **Boutons**, touche Jellyfin puis **Trouver mon Jellyfin**. L'adresse de départ suppose que Jellyfin
   tourne sur ce PC (`http://localhost:8096`).

Fermer la fenêtre n'arrête pas le programme. Il reste près de l'horloge ; un clic sur son icône rouvre la fenêtre.

## 2. Sur l'iPhone

1. Branche l'iPhone au PC, ouvre **Sideloadly**, dépose `Telecommande.ipa`, mets ton identifiant Apple, **Start**.
2. Au premier lancement : Réglages › Général › VPN et gestion de l'appareil › ton identifiant › **Faire confiance**.
   Le **mode développeur** doit être actif (Réglages › Confidentialité et sécurité).
3. Ouvre **Telecommande**, touche **Scanner le QR code** et vise l'écran du PC.
4. Accepte l'accès au **réseau local**, sinon l'app ne peut pas joindre le PC.

Avec un identifiant Apple gratuit, l'app est à réinstaller tous les 7 jours, et 3 apps installées ainsi sont
possibles en même temps (SideStore, Gadget et Toile comptent).

## Mettre à jour

- **PC :** sors le nouveau `TelecommandePC.exe` du .zip et lance-le. Il remplace la version qui tourne et garde tes
  boutons et la liaison avec l'iPhone. (Pour écraser l'ancien fichier, fais d'abord clic droit sur l'icône près de
  l'horloge › **Quitter**.)
- **iPhone :** installe le nouveau `Telecommande.ipa` par-dessus l'ancien avec Sideloadly, avec le même identifiant.

## 3. Le curseur façon Wiimote

La première fois, vise le rond en haut à gauche de l'écran et valide, puis celui en bas à droite. Ensuite, un
seul rond au centre suffit à chaque ouverture. Si le curseur se décale, vise le centre et touche **Recentrer**.

## Bon à savoir

- **Demandes « Oui / Non » de Windows, apps en administrateur, écran de connexion.** Windows interdit aux programmes
  ordinaires d'y toucher. Dans **Réglages**, active **Répondre aux demandes de Windows depuis l'iPhone**, puis réponds
  « Oui » une dernière fois avec la souris. Le programme s'installe dans `C:\Program Files\TelecommandePC` avec un service
  Windows, et s'autorise dans le pare-feu pour les réseaux privés. Tout téléphone relié peut alors accepter ces demandes :
  ne relie que le tien. Pour l'enlever, touche **Désactiver** au même endroit.
- **Réveiller le PC.** Le bouton envoie un signal de réveil, mais beaucoup de cartes Wi-Fi l'ignorent. Un câble
  Ethernet et l'option « Wake on LAN » du BIOS le rendent bien plus fiable. PC éteint, il faut le bouton du PC.
- **Netflix.** Sa vidéo peut apparaître noire sur le téléphone (protection anticopie). Elle reste normale sur l'écran.
- **Silencieux et Turbo.** Ces boutons envoient à G-Helper ses propres raccourcis (Ctrl+Maj+Alt+F16 et F18). Il doit
  être lancé sur le PC.
- **Mode cinéma.** Il ferme les fenêtres comme le ferait la croix. Une app avec un travail non enregistré pose sa
  question et reste ouverte ; l'iPhone propose alors de forcer.

## Si ça ne se connecte pas

1. Le PC et l'iPhone sont-ils sur le même Wi-Fi (pas le réseau « invité ») ?
2. Sur l'iPhone : Réglages › Confidentialité et sécurité › Réseau local › **Telecommande** activé.
3. Sur le PC : Pare-feu Windows › Autoriser une application › **TelecommandePC** coché en « Privé ».
