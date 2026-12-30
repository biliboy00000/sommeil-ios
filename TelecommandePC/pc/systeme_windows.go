package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"encoding/json"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	powrprof = windows.NewLazySystemDLL("powrprof.dll")

	pSendInput           = user32.NewProc("SendInput")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pSetCursorPos        = user32.NewProc("SetCursorPos")
	pVkKeyScan           = user32.NewProc("VkKeyScanW")
	pMapVirtualKey       = user32.NewProc("MapVirtualKeyW")
	pEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	pGetMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	pMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	pEnumWindows         = user32.NewProc("EnumWindows")
	pIsWindowVisible     = user32.NewProc("IsWindowVisible")
	pIsIconic            = user32.NewProc("IsIconic")
	pGetWindowText       = user32.NewProc("GetWindowTextW")
	pGetClassName        = user32.NewProc("GetClassNameW")
	pGetWindow           = user32.NewProc("GetWindow")
	pGetWindowLong       = user32.NewProc("GetWindowLongPtrW")
	pGetWindowPID        = user32.NewProc("GetWindowThreadProcessId")
	pPostMessage         = user32.NewProc("PostMessageW")
	pShowWindowAsync     = user32.NewProc("ShowWindowAsync")
	pSetForeground       = user32.NewProc("SetForegroundWindow")
	pGetForeground       = user32.NewProc("GetForegroundWindow")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pOpenInputDesktop    = user32.NewProc("OpenInputDesktop")
	pCloseDesktop        = user32.NewProc("CloseDesktop")
	pLockWorkStation     = user32.NewProc("LockWorkStation")
	pSetDpiContext       = user32.NewProc("SetProcessDpiAwarenessContext")
	pMessageBox          = user32.NewProc("MessageBoxW")
	pGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	pDwmGetAttribute     = dwmapi.NewProc("DwmGetWindowAttribute")
	pSetSuspendState     = powrprof.NewProc("SetSuspendState")
)

type rect struct{ G, H, D, B int32 }

type pc struct {
	accesUIA *uia
	capture  sync.Mutex
	gdi      surfaceGDI
	cible    *cible
	muProg   sync.Mutex
	progs    []Programme
	relais   relais
}

func nouveauSysteme() Systeme {
	// Sans cela, Windows donne de fausses coordonnées quand l'affichage est agrandi (125 %, 150 %…).
	perMonitorV2 := ^uintptr(3)
	pSetDpiContext.Call(perMonitorV2)
	return &pc{accesUIA: nouvelUIA(), cible: nouvelleCible(), relais: relais{installe: estInstalle()}}
}

// ------------------------------------------------------------------ écrans

func (p *pc) Ecrans() []Ecran {
	var l []Ecran
	muEcrans.Lock()
	defer muEcrans.Unlock()
	listeEcrans = nil
	pEnumDisplayMonitors.Call(0, 0, rappelEcran, 0)
	l = listeEcrans
	sort.SliceStable(l, func(i, j int) bool { return l[i].ID < l[j].ID })
	for i := range l {
		l[i].Nom = fmt.Sprintf("Écran %d", i+1)
	}
	if l == nil {
		x, _, _ := pGetSystemMetrics.Call(0)
		y, _, _ := pGetSystemMetrics.Call(1)
		l = []Ecran{{ID: "defaut", Nom: "Écran", L: max(1, int(x)), H: max(1, int(y)), Principal: true}}
	}
	return l
}

type infosMoniteur struct {
	Taille  uint32
	Zone    rect
	Travail rect
	Drap    uint32
	Nom     [32]uint16
}

var (
	muEcrans    sync.Mutex
	listeEcrans []Ecran
	rappelEcran = syscall.NewCallback(func(m, _, _, _ uintptr) uintptr {
		if i, ok := lireMoniteur(m); ok {
			listeEcrans = append(listeEcrans, Ecran{ID: windows.UTF16ToString(i.Nom[:]), X: int(i.Zone.G), Y: int(i.Zone.H),
				L: int(i.Zone.D - i.Zone.G), H: int(i.Zone.B - i.Zone.H), Principal: i.Drap&1 != 0})
		}
		return 1
	})
)

func lireMoniteur(m uintptr) (infosMoniteur, bool) {
	var i infosMoniteur
	i.Taille = uint32(unsafe.Sizeof(i))
	r, _, _ := pGetMonitorInfo.Call(m, uintptr(unsafe.Pointer(&i)))
	return i, r != 0
}

// ------------------------------------------------------------------ souris et clavier

type entreeSouris struct {
	Type   uint32
	_      uint32
	DX, DY int32
	Donnee uint32
	Drap   uint32
	Temps  uint32
	_      uint32
	Extra  uintptr
}

type entreeClavier struct {
	Type  uint32
	_     uint32
	VK    uint16
	Scan  uint16
	Drap  uint32
	Temps uint32
	_     uint32
	Extra uintptr
	_     [8]byte
}

func envoyerSouris(l ...entreeSouris) {
	if n, _, err := pSendInput.Call(uintptr(len(l)), uintptr(unsafe.Pointer(&l[0])), unsafe.Sizeof(l[0])); n == 0 {
		log.Println("souris refusée :", err)
	}
}

func envoyerClavier(l []entreeClavier) {
	for len(l) > 0 {
		n := min(len(l), 60)
		pSendInput.Call(uintptr(n), uintptr(unsafe.Pointer(&l[0])), unsafe.Sizeof(l[0]))
		if l = l[n:]; len(l) > 0 {
			time.Sleep(4 * time.Millisecond)
		}
	}
}

func (p *pc) PlacerSouris(x, y int) {
	if p.confier("Placer", Point{x, y}) {
		return
	}
	m := func(i uintptr) int { r, _, _ := pGetSystemMetrics.Call(i); return int(int32(r)) }
	x0, y0, l, h := m(76), m(77), m(78), m(79)
	if l < 2 || h < 2 {
		return
	}
	// demi-pixel ajouté : l'arrondi de Windows retombe alors sur le bon pixel
	envoyerSouris(entreeSouris{DX: int32(((x-x0)*65536 + 32768) / l), DY: int32(((y-y0)*65536 + 32768) / h), Drap: 0x1 | 0x8000 | 0x4000})
}

func (p *pc) PositionSouris() (int, int) {
	var pt struct{ X, Y int32 }
	if r, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		var q Point
		if p.relais.appel("Position", true, &q) == nil {
			return q.X, q.Y
		}
	}
	return int(pt.X), int(pt.Y)
}

// BougerSouris ajoute nous-mêmes le déplacement : le mouvement relatif de Windows passerait par
// l'accélération réglée pour la souris, en plus de celle du pavé tactile.
func (p *pc) BougerSouris(dx, dy int) {
	if p.confier("Bouger", Point{dx, dy}) {
		return
	}
	x, y := p.PositionSouris()
	p.PlacerSouris(x+dx, y+dy)
}

func (p *pc) BoutonSouris(b string, appui bool) {
	if p.confier("Bouton", AppuiSouris{b, appui}) {
		return
	}
	d := map[string][2]uint32{"gauche": {0x2, 0x4}, "droit": {0x8, 0x10}, "milieu": {0x20, 0x40}}[b]
	if appui {
		envoyerSouris(entreeSouris{Drap: d[0]})
	} else {
		envoyerSouris(entreeSouris{Drap: d[1]})
	}
}

func (p *pc) Molette(dx, dy int) {
	if p.confier("Molette", Point{dx, dy}) {
		return
	}
	if dy != 0 {
		envoyerSouris(entreeSouris{Donnee: uint32(int32(dy)), Drap: 0x800})
	}
	if dx != 0 {
		envoyerSouris(entreeSouris{Donnee: uint32(int32(dx)), Drap: 0x1000})
	}
}

func (p *pc) Texte(s string) {
	if p.confier("Texte", s) {
		return
	}
	var l []entreeClavier
	for _, r := range s {
		if r == '\n' || r == '\r' {
			l = append(l, frappe(0x0D, false), frappe(0x0D, true))
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			l = append(l, entreeClavier{Type: 1, Scan: u, Drap: 4}, entreeClavier{Type: 1, Scan: u, Drap: 4 | 2})
		}
	}
	if len(l) > 0 {
		envoyerClavier(l)
	}
}

func frappe(vk uint16, relache bool) entreeClavier {
	sc, _, _ := pMapVirtualKey.Call(uintptr(vk), 0)
	e := entreeClavier{Type: 1, VK: vk, Scan: uint16(sc)}
	switch {
	case vk >= 0x21 && vk <= 0x28, vk == 0x2C, vk == 0x2D, vk == 0x2E, vk == 0x5B, vk == 0x5D, vk >= 0xA6 && vk <= 0xB7:
		e.Drap |= 1 // touche « étendue »
	}
	if relache {
		e.Drap |= 2
	}
	return e
}

func (p *pc) Touches(noms []string, fois int) error {
	var rien bool
	if err := p.relais.appel("Touches", FrappeTouches{noms, fois}, &rien); err != errSansAssistant {
		return err
	}
	var vks []uint16
	for _, n := range noms {
		vk, ok := codesTouches[strings.ToLower(n)]
		if !ok {
			u := utf16.Encode([]rune(n))
			if len(u) != 1 {
				return fmt.Errorf("touche « %s » inconnue", n)
			}
			r, _, _ := pVkKeyScan.Call(uintptr(u[0]))
			if int16(r) == -1 {
				return fmt.Errorf("la touche « %s » n'existe pas sur le clavier du PC", n)
			}
			vk = uint16(r & 0xFF)
			if r&0x100 != 0 {
				vks = append(vks, 0x10)
			}
			if r&0x600 == 0x600 { // AltGr
				vks = append(vks, 0x11, 0x12)
			}
		}
		vks = append(vks, vk)
	}
	for i := 0; i < fois; i++ {
		var l []entreeClavier
		for _, v := range vks {
			l = append(l, frappe(v, false))
		}
		for k := len(vks) - 1; k >= 0; k-- {
			l = append(l, frappe(vks[k], true))
		}
		envoyerClavier(l)
	}
	return nil
}

// ------------------------------------------------------------------ fenêtres

var (
	muFen     sync.Mutex
	listeFen  []uintptr
	rappelFen = syscall.NewCallback(func(h, _ uintptr) uintptr {
		listeFen = append(listeFen, h)
		return 1
	})
	classesSysteme = map[string]bool{"Progman": true, "WorkerW": true, "Shell_TrayWnd": true, "Shell_SecondaryTrayWnd": true,
		"Windows.UI.Core.CoreWindow": true, "NotifyIconOverflowWindow": true, "TopLevelWindowForOverflowXamlIsland": true,
		"XamlExplorerHostIslandWindow": true}
	appsSysteme = map[string]bool{"textinputhost.exe": true, "searchhost.exe": true, "startmenuexperiencehost.exe": true,
		"shellexperiencehost.exe": true, "lockapp.exe": true, "widgets.exe": true}
)

func toutesFenetres() []uintptr {
	muFen.Lock()
	defer muFen.Unlock()
	listeFen = nil
	pEnumWindows.Call(rappelFen, 0)
	return listeFen
}

func titreFenetre(h uintptr) string {
	var b [512]uint16
	pGetWindowText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return windows.UTF16ToString(b[:])
}

func classeFenetre(h uintptr) string {
	var b [256]uint16
	pGetClassName.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return windows.UTF16ToString(b[:])
}

func pidFenetre(h uintptr) uint32 {
	var pid uint32
	pGetWindowPID.Call(h, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func programmeDe(pid uint32) string {
	k, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(k)
	b := make([]uint16, 1024)
	n := uint32(len(b))
	if windows.QueryFullProcessImageName(k, 0, &b[0], &n) != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(b[:n]))
}

// vraieFenetre : ce que l'on verrait dans la barre des tâches.
func vraieFenetre(h uintptr) bool {
	if v, _, _ := pIsWindowVisible.Call(h); v == 0 {
		return false
	}
	var cachee uint32
	pDwmGetAttribute.Call(h, 14, uintptr(unsafe.Pointer(&cachee)), 4)
	if cachee != 0 {
		return false
	}
	ex, _, _ := pGetWindowLong.Call(h, ^uintptr(19)) // GWL_EXSTYLE = -20
	parent, _, _ := pGetWindow.Call(h, 4)
	if ex&0x40000 == 0 && (ex&0x80 != 0 || ex&0x08000000 != 0 || parent != 0) {
		return false
	}
	return !classesSysteme[classeFenetre(h)]
}

func (p *pc) Fenetres() []Fenetre {
	var l []Fenetre
	moi := uint32(os.Getpid())
	for _, h := range toutesFenetres() {
		if !vraieFenetre(h) {
			continue
		}
		t, pid := titreFenetre(h), pidFenetre(h)
		if t == "" || pid == moi {
			continue
		}
		app := programmeDe(pid)
		if appsSysteme[strings.ToLower(app)] {
			continue
		}
		if app == "" || strings.EqualFold(app, "ApplicationFrameHost.exe") {
			app = t // les apps du Microsoft Store partagent le même programme
		}
		l = append(l, Fenetre{ID: uint64(h), Titre: t, App: app})
	}
	return l
}

func (p *pc) Fermer(ids []uint64) {
	for _, h := range ids {
		pPostMessage.Call(uintptr(h), 0x10, 0, 0) // WM_CLOSE
	}
}

func (p *pc) ForcerFermeture(ids []uint64) {
	ouvertes := map[uint64]bool{} // seulement des fenêtres d'apps encore là, jamais un numéro quelconque
	for _, f := range p.Fenetres() {
		ouvertes[f.ID] = true
	}
	for _, h := range ids {
		if !ouvertes[h] {
			continue
		}
		pid := pidFenetre(uintptr(h))
		if strings.EqualFold(programmeDe(pid), "explorer.exe") {
			pPostMessage.Call(uintptr(h), 0x10, 0, 0)
			continue
		}
		k, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
		if err != nil {
			log.Println("fermeture forcée :", err)
			continue
		}
		_ = windows.TerminateProcess(k, 1)
		windows.CloseHandle(k)
	}
}

func mettreDevant(h uintptr) {
	if v, _, _ := pIsIconic.Call(h); v != 0 {
		pShowWindowAsync.Call(h, 9)
		time.Sleep(120 * time.Millisecond)
	}
	// Windows ne laisse passer au premier plan que le programme qui vient d'envoyer une entrée.
	envoyerSouris(entreeSouris{})
	pSetForeground.Call(h)
}

// chercherFenetre trouve une fenêtre par son titre (et, pour un site, seulement parmi les navigateurs).
func chercherFenetre(titre string, navigateur bool) uintptr {
	titre = strings.ToLower(titre)
	if len([]rune(titre)) < 3 {
		return 0
	}
	for _, h := range toutesFenetres() {
		if !vraieFenetre(h) || !strings.Contains(strings.ToLower(titreFenetre(h)), titre) {
			continue
		}
		c := classeFenetre(h)
		if navigateur && c != "MozillaWindowClass" {
			switch strings.ToLower(programmeDe(pidFenetre(h))) {
			case "chrome.exe", "msedge.exe", "brave.exe", "opera.exe", "vivaldi.exe", "arc.exe", "chromium.exe", "opera_gx.exe":
			default:
				continue
			}
		}
		return h
	}
	return 0
}

// amener met la fenêtre devant et, avec plusieurs écrans, la place sur celui qui a été choisi.
func amener(h uintptr, e Ecran) {
	if !e.Principal {
		m, _, _ := pMonitorFromWindow.Call(h, 2)
		if i, ok := lireMoniteur(m); ok && windows.UTF16ToString(i.Nom[:]) != e.ID {
			pShowWindowAsync.Call(h, 9)
			time.Sleep(150 * time.Millisecond)
			pSetWindowPos.Call(h, 0, uintptr(e.X+40), uintptr(e.Y+40), uintptr(e.L-80), uintptr(e.H-80), 0x4|0x10|0x4000)
			time.Sleep(100 * time.Millisecond)
			pShowWindowAsync.Call(h, 3)
		}
	}
	mettreDevant(h)
}

func executerShell(fichier, args string) error {
	f, err := windows.UTF16PtrFromString(fichier)
	if err != nil {
		return err
	}
	var a *uint16
	if args != "" {
		if a, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	envoyerSouris(entreeSouris{})
	return windows.ShellExecute(0, nil, f, a, nil, windows.SW_SHOWNORMAL)
}

func suivreOuverture(titre string, navigateur bool, e Ecran) {
	go func() {
		for i := 0; i < 24; i++ {
			time.Sleep(300 * time.Millisecond)
			if h := chercherFenetre(titre, navigateur); h != 0 {
				amener(h, e)
				return
			}
		}
	}()
}

func (p *pc) OuvrirSite(u, titre string, e Ecran) error {
	if h := chercherFenetre(titre, true); h != 0 { // déjà ouvert : on y revient sans créer d'onglet
		amener(h, e)
		return nil
	}
	if err := executerShell(u, ""); err != nil {
		return fmt.Errorf("impossible d'ouvrir le navigateur : %w", err)
	}
	suivreOuverture(titre, true, e)
	return nil
}

func (p *pc) Lancer(v, args, titre string, e Ecran) error {
	var err error
	if id, ok := strings.CutPrefix(v, "app:"); ok {
		err = executerShell("explorer.exe", `shell:AppsFolder\`+id)
	} else {
		err = executerShell(strings.Trim(v, `"`), args)
	}
	if err != nil {
		return fmt.Errorf("« %s » ne se lance pas : %w", titre, err)
	}
	suivreOuverture(titre, false, e)
	return nil
}

func (p *pc) Steam() error {
	if err := executerShell("steam://open/bigpicture", ""); err != nil {
		return errors.New("Steam n'est pas installé sur ce PC")
	}
	suivreOuverture("big picture", false, Ecran{Principal: true})
	return nil
}

// Bureau : Win+D est une bascule, on ne l'envoie donc pas si le bureau est déjà affiché.
func (p *pc) Bureau() {
	h, _, _ := pGetForeground.Call()
	if c := classeFenetre(h); c == "Progman" || c == "WorkerW" {
		visible := false
		for _, f := range p.Fenetres() {
			if v, _, _ := pIsIconic.Call(uintptr(f.ID)); v == 0 {
				visible = true
			}
		}
		if !visible {
			return
		}
	}
	_ = p.Touches([]string{"win", "d"}, 1)
}

// ------------------------------------------------------------------ éclairage nocturne, alimentation

const cleNuit = `Software\Microsoft\Windows\CurrentVersion\CloudStore\Store\DefaultAccount\Current\default$windows.data.bluelightreduction.bluelightreductionstate\windows.data.bluelightreduction.bluelightreductionstate`

func (p *pc) CouperEclairageNuit() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, cleNuit, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil // jamais utilisé sur ce PC
	} else if err != nil {
		return false, err
	}
	defer k.Close()
	d, _, err := k.GetBinaryValue("Data")
	if err != nil {
		return false, err
	}
	oui, _, err := nuitAllumee(d)
	if err != nil || !oui {
		return false, err
	}
	n, err := eteindreNuit(d)
	if err != nil {
		return true, err
	}
	return true, k.SetBinaryValue("Data", n)
}

func droitArret() {
	var j windows.Token
	if windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &j) != nil {
		return
	}
	defer j.Close()
	var id windows.LUID
	nom, _ := windows.UTF16PtrFromString("SeShutdownPrivilege")
	if windows.LookupPrivilegeValue(nil, nom, &id) != nil {
		return
	}
	t := windows.Tokenprivileges{PrivilegeCount: 1}
	t.Privileges[0] = windows.LUIDAndAttributes{Luid: id, Attributes: windows.SE_PRIVILEGE_ENABLED}
	_ = windows.AdjustTokenPrivileges(j, false, &t, 0, nil, nil)
}

func commandeCachee(nom string, args ...string) *exec.Cmd {
	c := exec.Command(nom, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}

func (p *pc) Alimentation(a string) error {
	systeme32, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	switch a {
	case "eteindre":
		return commandeCachee(filepath.Join(systeme32, "shutdown.exe"), "/s", "/t", "0").Run()
	case "redemarrer":
		return commandeCachee(filepath.Join(systeme32, "shutdown.exe"), "/r", "/t", "0").Run()
	case "veille":
		droitArret()
		if r, _, err := pSetSuspendState.Call(0, 0, 0); r == 0 {
			return fmt.Errorf("Windows refuse la mise en veille : %v", err)
		}
	case "verrouiller":
		pLockWorkStation.Call()
	case "ecran":
		pPostMessage.Call(0xFFFF, 0x112, 0xF170, 2)
	}
	return nil
}

func (p *pc) Verrouille() bool {
	d, _, _ := pOpenInputDesktop.Call(0, 0, 0x100)
	if d == 0 {
		return true
	}
	pCloseDesktop.Call(d)
	return false
}

func (p *pc) AdressesMAC() []string {
	l := []string{}
	ifs, _ := net.Interfaces()
	locales := strings.Join(adressesLocales(), ",") + ","
	for _, i := range ifs {
		if len(i.HardwareAddr) != 6 || i.Flags&net.FlagUp == 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if ip, _, err := net.ParseCIDR(a.String()); err == nil && ip.To4() != nil && strings.Contains(locales, ip.String()+",") {
				l = append(l, i.HardwareAddr.String())
				break
			}
		}
	}
	return l
}

// ------------------------------------------------------------------ programmes installés, démarrage

func (p *pc) Programmes() []Programme {
	p.muProg.Lock()
	defer p.muProg.Unlock()
	if p.progs != nil {
		return p.progs
	}
	systeme32, _ := windows.GetSystemDirectory()
	b, err := commandeCachee(filepath.Join(systeme32, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding=[Text.Encoding]::UTF8; ConvertTo-Json -Compress @(Get-StartApps | Select-Object Name,AppID)").Output()
	if err != nil {
		log.Println("liste des programmes :", err)
		return []Programme{}
	}
	var l []struct{ Name, AppID string }
	if err := json.Unmarshal(b, &l); err != nil {
		log.Println("liste des programmes :", err)
		return []Programme{}
	}
	r := []Programme{}
	for _, a := range l {
		if a.Name != "" && a.AppID != "" && !strings.HasPrefix(a.AppID, "http") {
			r = append(r, Programme{a.Name, "app:" + a.AppID})
		}
	}
	sort.Slice(r, func(i, j int) bool { return strings.ToLower(r[i].Nom) < strings.ToLower(r[j].Nom) })
	p.progs = r
	return r
}

// parcourirProcessus appelle f pour chaque programme en cours, jusqu'à ce qu'il rende vrai.
func parcourirProcessus(f func(nom string, pid uint32) bool) bool {
	photo, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(photo)
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(photo, &e); err == nil; err = windows.Process32Next(photo, &e) {
		if f(strings.ToLower(windows.UTF16ToString(e.ExeFile[:])), e.ProcessID) {
			return true
		}
	}
	return false
}

func (p *pc) ConfigGHelper() (bool, []byte) {
	if !parcourirProcessus(func(nom string, _ uint32) bool { return nom == "ghelper.exe" }) {
		return false, nil
	}
	b, _ := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "GHelper", "config.json"))
	return true, b
}

// remplacerAncien arrête les autres exemplaires de ce programme (et rien d'autre).
func remplacerAncien() {
	parcourirProcessus(func(nom string, pid uint32) bool {
		if strings.HasPrefix(nom, "telecommandepc") && strings.HasSuffix(nom, ".exe") && pid != uint32(os.Getpid()) {
			if k, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
				_ = windows.TerminateProcess(k, 0)
				windows.CloseHandle(k)
			}
		}
		return false
	})
}

// suivreDemarrage : si « Lancer avec Windows » était coché pour une version rangée ailleurs, vise celle-ci.
func (p *pc) suivreDemarrage() {
	if serviceAilleurs() {
		return // c'est la version installée qui démarre avec Windows
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, cleDemarrage, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	_, _, err = k.GetStringValue("TelecommandePC")
	k.Close()
	if err == nil && !p.AuDemarrage() {
		_ = p.ReglerAuDemarrage(true)
	}
}

const cleDemarrage = `Software\Microsoft\Windows\CurrentVersion\Run`

func (p *pc) AuDemarrage() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, cleDemarrage, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("TelecommandePC")
	moi, _ := os.Executable()
	return err == nil && strings.Contains(strings.ToLower(v), strings.ToLower(moi))
}

func (p *pc) ReglerAuDemarrage(oui bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, cleDemarrage, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !oui {
		if err := k.DeleteValue("TelecommandePC"); !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	moi, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("TelecommandePC", `"`+moi+`" -demarrage`)
}

// OuvrirReglages : fenêtre Edge sans barre d'adresse (Edge est toujours présent), sinon le navigateur.
func (p *pc) OuvrirReglages(u string) {
	if h := chercherFenetre("Télécommande PC", false); h != 0 {
		mettreDevant(h)
		return
	}
	if err := executerShell("msedge.exe", "--app="+u+" --window-size=1180,820"); err != nil {
		if err := executerShell(u, ""); err != nil {
			log.Println("ouverture des réglages :", err)
		}
	}
}

func fatal(m string) {
	log.Println(m)
	t, _ := windows.UTF16PtrFromString("Télécommande PC")
	c, _ := windows.UTF16PtrFromString(m)
	pMessageBox.Call(0, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)), 0x10)
	os.Exit(1)
}

func barreDesTaches(ouvrir func()) {
	(&pc{}).suivreDemarrage()
	systray.Run(func() {
		systray.SetIcon(iconeApp)
		systray.SetTooltip("Télécommande PC")
		systray.SetOnTapped(ouvrir)
		o := systray.AddMenuItem("Modifier les boutons", "")
		systray.AddSeparator()
		q := systray.AddMenuItem("Quitter", "")
		go func() {
			for {
				select {
				case <-o.ClickedCh:
					ouvrir()
				case <-q.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}, func() {})
}
