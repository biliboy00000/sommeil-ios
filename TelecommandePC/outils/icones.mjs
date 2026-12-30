// Fabrique les icônes fournies, la bibliothèque de l'éditeur, l'icône Windows et celle de l'app iPhone.
// node outils/icones.mjs <dossier de simple-icons> <dossier de lucide-static>   (demande playwright)
// Logos : simple-icons (CC0). Symboles : Lucide (licence ISC).
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
const { chromium } = createRequire('/opt/node-tools/node_modules/')('playwright');
const [si, lu] = process.argv.slice(2);
const ici = path.dirname(new URL(import.meta.url).pathname), racine = path.join(ici, '..');
const chemin = n => fs.readFileSync(`${si}/icons/${n}.svg`, 'utf8').match(/<path d="([^"]+)"/)[1];
const interieur = n => fs.readFileSync(`${lu}/icons/${n}.svg`, 'utf8').replace(/<!--.*?-->/s, '').replace(/^[\s\S]*?<svg[\s\S]*?>/, '').replace('</svg>', '').replace(/\s+/g, ' ').trim();

const logos = { jellyfin: ['Jellyfin', '#00A4DC'], youtube: ['YouTube', '#FF0033'], netflix: ['Netflix', '#E50914'], steam: ['Steam', '#FFFFFF'],
  spotify: ['Spotify', '#1ED760'], twitch: ['Twitch', '#A970FF'], discord: ['Discord', '#7984F5'], plex: ['Plex', '#EBAF00'], crunchyroll: ['Crunchyroll', '#FF5E00'],
  vlcmediaplayer: ['VLC', '#FF8800'], kodi: ['Kodi', '#17B2E7'], deezer: ['Deezer', '#A238FF'], youtubemusic: ['YouTube Music', '#FF0033'], appletv: ['Apple TV', '#FFFFFF'],
  max: ['Max', '#FFFFFF'], paramountplus: ['Paramount+', '#2E7BFF'], dazn: ['DAZN', '#F8F8F5'], soundcloud: ['SoundCloud', '#FF5500'], epicgames: ['Epic Games', '#FFFFFF'],
  ubisoft: ['Ubisoft', '#FFFFFF'], ea: ['EA', '#FFFFFF'], battledotnet: ['Battle.net', '#4381C3'], playstation: ['PlayStation', '#4C8DFF'], nvidia: ['NVIDIA', '#76B900'],
  obsstudio: ['OBS', '#FFFFFF'], googlechrome: ['Chrome', '#5C9DFF'], firefoxbrowser: ['Firefox', '#FF7139'], reddit: ['Reddit', '#FF4500'], gmail: ['Gmail', '#EA4335'], github: ['GitHub', '#FFFFFF'] };
const symboles = { power: 'Alimentation', moon: 'Veille', lock: 'Verrouiller', monitor: 'Écran', tv: 'Télé', 'gamepad-2': 'Manette', film: 'Film', clapperboard: 'Clap', popcorn: 'Popcorn',
  music: 'Musique', headphones: 'Casque', radio: 'Radio', mic: 'Micro', 'volume-2': 'Volume', 'volume-x': 'Muet', play: 'Lecture', pause: 'Pause', 'skip-forward': 'Suivant', 'maximize': 'Plein écran',
  globe: 'Site', search: 'Recherche', star: 'Favori', heart: 'Cœur', house: 'Maison', folder: 'Dossier', image: 'Photo', camera: 'Caméra', keyboard: 'Clavier', mouse: 'Souris',
  'layout-grid': 'Grille', settings: 'Réglages', terminal: 'Terminal', 'file-text': 'Document', mail: 'Mail', 'message-circle': 'Message', calendar: 'Calendrier', clock: 'Horloge', cloud: 'Nuage',
  sun: 'Soleil', lightbulb: 'Lumière', 'refresh-cw': 'Actualiser', x: 'Fermer', download: 'Téléchargement', 'shopping-cart': 'Achats', newspaper: 'Actualités', trophy: 'Sport', book: 'Livre', rocket: 'Fusée', feather: 'Plume', gauge: 'Compteur', fan: 'Ventilateur', zap: 'Éclair', wrench: 'Outil', 'crosshair': 'Viseur' };

const bib = [];
for (const [n, [nom, c]] of Object.entries(logos)) bib.push({ n: nom, c, s: `<path fill="currentColor" d="${chemin(n)}"/>` });
for (const [n, nom] of Object.entries(symboles)) bib.push({ n: nom, c: '#F2F0EB', s: `<g fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">${interieur(n)}</g>` });
fs.writeFileSync(`${racine}/pc/bibliotheque.json`, JSON.stringify(bib));

const tuile = (s, c, t = 0.56) => `<svg xmlns="http://www.w3.org/2000/svg" width="192" height="192" viewBox="0 0 192 192" color="${c}"><svg x="${96 - 96 * t}" y="${96 - 96 * t}" width="${192 * t}" height="${192 * t}" viewBox="0 0 24 24">${s}</svg></svg>`;
const logo = (n, t) => tuile(`<path fill="currentColor" d="${chemin(n)}"/>`, logos[n][1], t);
const svg = c => `<svg xmlns="http://www.w3.org/2000/svg" width="192" height="192" viewBox="0 0 192 192">${c}</svg>`;
const trait = (n, c) => tuile(`<g fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${interieur(n)}</g>`, c, 0.54);
const ordi = fs.readFileSync(`${ici}/ordinateur-dessin.png`).toString('base64');
// Les quatre derniers reprennent le dessin d'Adam : carrés bleu ciel, hexagone rouge, viseur blanc, ordinateur.
const defauts = {
  alimentation: tuile(`<g fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">${interieur('power')}</g>`, '#FF5A4F', 0.54),
  jellyfin: logo('jellyfin', 0.6), youtube: logo('youtube', 0.66), netflix: logo('netflix', 0.56), steam: logo('steam', 0.64),
  silencieux: trait('feather', '#8FD6E8'), turbo: trait('rocket', '#FF8A3D'),
  bureau: svg([[44, 44], [101, 44], [44, 101], [101, 101]].map(([x, y]) => `<rect x="${x}" y="${y}" width="47" height="47" rx="5" fill="#8FD6E8"/>`).join('')),
  cinema: svg(`<path d="M96 28 155 62v68l-59 34-59-34V62Z" fill="none" stroke="#FF3B3F" stroke-width="8" stroke-linejoin="round"/><path d="M82 72v48l40-24Z" fill="#FF3B3F" stroke="#FF3B3F" stroke-width="6" stroke-linejoin="round"/>`),
  pointeur: svg(`<g stroke="#fff" stroke-width="9" stroke-linecap="round"><path d="M96 36v34M96 122v34M36 96h34M122 96h34"/></g><circle cx="96" cy="96" r="6.5" fill="#fff"/>`),
  ordinateur: svg(`<image x="26" y="33" width="140" height="126" href="data:image/png;base64,${ordi}"/>`),
};
// Icône de l'app : une télécommande vue de face, avec les couleurs des boutons.
const app = t => `<svg xmlns="http://www.w3.org/2000/svg" width="${t}" height="${t}" viewBox="0 0 1024 1024"><defs><linearGradient id="a" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2B4A5E"/><stop offset="1" stop-color="#101820"/></linearGradient></defs>
<rect width="1024" height="1024" fill="url(#a)"/><g transform="rotate(24 512 512)"><rect x="338" y="96" width="348" height="832" rx="112" fill="#F2F0EB"/><circle cx="434" cy="200" r="38" fill="#FF3B3F"/>
<circle cx="512" cy="412" r="126" fill="#1A2229"/><circle cx="512" cy="412" r="48" fill="#8FD6E8"/><g fill="#1A2229"><circle cx="434" cy="634" r="38"/><circle cx="590" cy="634" r="38"/><circle cx="434" cy="746" r="38"/><circle cx="590" cy="746" r="38"/></g></g></svg>`;

const nav = await chromium.launch(); const pg = await nav.newPage();
const png = async (s, t) => { await pg.setViewportSize({ width: t, height: t }); await pg.setContent(`<style>*{margin:0}svg{display:block}</style>${s}`); return pg.screenshot({ omitBackground: true }); };
for (const [n, s] of Object.entries(defauts)) fs.writeFileSync(`${racine}/pc/icones/${n}.png`, await png(s, 192));
fs.writeFileSync(`${racine}/ios/App/Assets.xcassets/AppIcon.appiconset/icone.png`, await png(app(1024), 1024));
const rond = t => app(t).replace('<rect width="1024" height="1024"', '<rect width="1024" height="1024" rx="230"');
fs.writeFileSync('/tmp/app256.png', await png(rond(256), 256));
await pg.setViewportSize({ width: 900, height: 340 });
await pg.setContent(`<body style="background:#101318;display:flex;flex-wrap:wrap;gap:8px">${Object.values(defauts).map(s => `<div style="background:#1E2128;border-radius:26px;width:100px;height:100px">${s.replace('width="192" height="192"', 'width="100" height="100"')}</div>`).join('')}${app(140)}`);
await pg.screenshot({ path: '/tmp/planche.png' });
await nav.close();
