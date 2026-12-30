package main

// Fenêtres protégées. Windows empêche un programme ordinaire de cliquer sur la demande « Oui / Non » de
// l'administrateur, sur l'écran de connexion et dans les apps lancées en administrateur. Comme les autres
// outils de prise en main à distance, on installe donc (si l'utilisateur l'active) un service Windows :
// il lance dans la session un petit assistant qui ne sait faire que trois choses, bouger la souris,
// taper au clavier et photographier l'écran. Tout le reste garde les droits ordinaires.
//
// L'assistant n'écoute que sur ce PC (canal nommé) et n'obéit qu'au programme rangé dans Program Files,
// que seul un administrateur peut modifier.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/rpc"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	nomService = "TelecommandePC"
	nomCanal   = `\\.\pipe\TelecommandePC-assistant`
	// Lire et écrire, sans le droit de créer une autre entrée du canal (qui permettrait de l'imiter).
	accesCanal = 0x12019b
)

var (
	pSetThreadDesktop     = user32.NewProc("SetThreadDesktop")
	pGetUserObjectInfo    = user32.NewProc("GetUserObjectInformationW")
	pGetPipeClientProcess = kernel32.NewProc("GetNamedPipeClientProcessId")
	pShellExecuteEx       = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
)

func cheminInstalle() string {
	d, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		d = `C:\Program Files`
	}
	return filepath.Join(d, "TelecommandePC", "TelecommandePC.exe")
}

func estInstalle() bool {
	moi, err := os.Executable()
	return err == nil && strings.EqualFold(moi, cheminInstalle())
}

func serviceInstalle() bool {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(m)
	n, _ := windows.UTF16PtrFromString(nomService)
	s, err := windows.OpenService(m, n, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	windows.CloseServiceHandle(s)
	return true
}

func cheminProcessus(pid uint32) string {
	k, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(k)
	b := make([]uint16, 2048)
	n := uint32(len(b))
	if windows.QueryFullProcessImageName(k, 0, &b[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(b[:n])
}

// ------------------------------------------------------------------ l'assistant (droits du système)

// bureauActif exécute des travaux sur un fil attaché au bureau que l'utilisateur voit : l'ordinaire,
// ou celui, séparé, où Windows affiche ses demandes et l'écran de connexion.
type bureauActif chan func()

func nouveauBureauActif() bureauActif {
	b := make(bureauActif)
	go func() {
		runtime.LockOSThread()
		var tenu uintptr
		nom := ""
		for f := range b {
			if h, _, _ := pOpenInputDesktop.Call(0, 0, 0x02000000); h != 0 {
				n := nomBureau(h)
				if n == nom {
					pCloseDesktop.Call(h)
				} else if r, _, err := pSetThreadDesktop.Call(h); r == 0 {
					log.Println("bureau", n, ":", err)
					pCloseDesktop.Call(h)
				} else {
					if tenu != 0 {
						pCloseDesktop.Call(tenu)
					}
					tenu, nom = h, n
					log.Println("bureau suivi :", n)
				}
			}
			f()
		}
	}()
	return b
}

func (b bureauActif) faire(f func()) {
	fini := make(chan struct{})
	b <- func() { defer close(fini); f() }
	<-fini
}

func nomBureau(h uintptr) string {
	var b [128]uint16
	var n uint32
	pGetUserObjectInfo.Call(h, 2, uintptr(unsafe.Pointer(&b[0])), unsafe.Sizeof(b), uintptr(unsafe.Pointer(&n)))
	return windows.UTF16ToString(b[:])
}

type (
	Point       struct{ X, Y int }
	AppuiSouris struct {
		Bouton string
		Appui  bool
	}
	FrappeTouches struct {
		Noms []string
		Fois int
	}
	Zone      struct{ X, Y, L, H int }
	Assistant struct {
		p             *pc
		mains, regard bureauActif
	}
)

func (a *Assistant) Placer(q Point, _ *bool) error {
	a.mains.faire(func() { a.p.PlacerSouris(q.X, q.Y) })
	return nil
}
func (a *Assistant) Bouger(q Point, _ *bool) error {
	a.mains.faire(func() { a.p.BougerSouris(q.X, q.Y) })
	return nil
}
func (a *Assistant) Bouton(q AppuiSouris, _ *bool) error {
	a.mains.faire(func() { a.p.BoutonSouris(q.Bouton, q.Appui) })
	return nil
}
func (a *Assistant) Molette(q Point, _ *bool) error {
	a.mains.faire(func() { a.p.Molette(q.X, q.Y) })
	return nil
}
func (a *Assistant) Texte(q string, _ *bool) error {
	a.mains.faire(func() { a.p.Texte(q) })
	return nil
}
func (a *Assistant) Touches(q FrappeTouches, _ *bool) (err error) {
	a.mains.faire(func() { err = a.p.Touches(q.Noms, min(q.Fois, 100)) })
	return
}
func (a *Assistant) Position(_ bool, r *Point) error {
	a.mains.faire(func() { r.X, r.Y = a.p.PositionSouris() })
	return nil
}
func (a *Assistant) Capturer(q Zone, r *Capture) (err error) {
	if q.L < 1 || q.H < 1 || q.L > 16384 || q.H > 16384 {
		return errors.New("zone incorrecte")
	}
	a.regard.faire(func() { err = a.p.Capturer(r, q.X, q.Y, q.L, q.H) })
	return
}

func assistant() error {
	pSetDpiContext.Call(^uintptr(3))
	l, err := winio.ListenPipe(nomCanal, &winio.PipeConfig{InputBufferSize: 1 << 16, OutputBufferSize: 1 << 20,
		SecurityDescriptor: "O:SYG:SYD:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;0x12019b;;;IU)"})
	if err != nil {
		return err
	}
	s := rpc.NewServer()
	if err := s.RegisterName("A", &Assistant{p: &pc{}, mains: nouveauBureauActif(), regard: nouveauBureauActif()}); err != nil {
		return err
	}
	moi, err := os.Executable()
	if err != nil {
		return err
	}
	log.Println("assistant prêt")
	for {
		k, err := l.Accept()
		if err != nil {
			return err
		}
		var pid uint32
		if f, ok := k.(interface{ Fd() uintptr }); ok {
			pGetPipeClientProcess.Call(f.Fd(), uintptr(unsafe.Pointer(&pid)))
		}
		if c := cheminProcessus(pid); pid == 0 || !strings.EqualFold(c, moi) {
			log.Println("refusé :", pid, c)
			k.Close()
			continue
		}
		log.Println("programme relié", pid)
		go s.ServeConn(k)
	}
}

// ------------------------------------------------------------------ côté programme ordinaire

type relais struct {
	mu       sync.Mutex
	c        *rpc.Client
	essaye   time.Time
	installe bool
}

func (r *relais) lien() *rpc.Client {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c != nil || !r.installe || time.Since(r.essaye) < 2*time.Second {
		return r.c
	}
	r.essaye = time.Now()
	ctx, fin := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer fin()
	k, err := winio.DialPipeAccess(ctx, nomCanal, accesCanal)
	if err != nil {
		return nil
	}
	if !canalDuSysteme(k) {
		log.Println("canal de l'assistant : propriétaire inattendu")
		k.Close()
		return nil
	}
	r.c = rpc.NewClient(k)
	log.Println("assistant relié")
	return r.c
}

// canalDuSysteme : le canal a bien été créé par le service, pas par un programme qui l'imiterait.
func canalDuSysteme(k io.ReadWriteCloser) bool {
	f, ok := k.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	d, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	o, _, err := d.Owner()
	return err == nil && o != nil && o.IsWellKnown(windows.WinLocalSystemSid)
}

var errSansAssistant = errors.New("assistant absent")

func (r *relais) appel(m string, q, rep any) error {
	c := r.lien()
	if c == nil {
		return errSansAssistant
	}
	a := c.Go("A."+m, q, rep, make(chan *rpc.Call, 1))
	select {
	case <-a.Done:
		var refus rpc.ServerError
		if a.Error == nil || errors.As(a.Error, &refus) {
			return a.Error
		}
	case <-time.After(3 * time.Second):
		a.Error = errors.New("l'assistant ne répond pas")
	}
	r.mu.Lock()
	if r.c == c {
		r.c = nil
	}
	r.mu.Unlock()
	c.Close()
	log.Println("assistant perdu :", a.Error)
	return a.Error
}

// confier rend vrai si l'assistant s'est chargé du geste. Un geste dont on ignore le sort n'est pas refait.
func (p *pc) confier(m string, q any) bool {
	var rien bool
	return p.relais.appel(m, q, &rien) != errSansAssistant
}

func (p *pc) Protection() string {
	switch {
	case p.relais.lien() != nil:
		return "active"
	case serviceInstalle():
		return "installee"
	}
	return ""
}

func (p *pc) InstallerProtection() error {
	moi, err := os.Executable()
	if err != nil {
		return err
	}
	if err := enAdministrateur(moi, fmt.Sprintf("-installer -parent %d", os.Getpid())); err != nil {
		return err
	}
	p.relais.mu.Lock()
	p.relais.essaye = time.Time{}
	p.relais.mu.Unlock()
	if !estInstalle() {
		time.AfterFunc(600*time.Millisecond, func() { _ = lancerInstalle("-demarrage") }) // prend notre place
	}
	return nil
}

func (p *pc) RetirerProtection() error {
	moi, err := os.Executable()
	if err != nil {
		return err
	}
	return enAdministrateur(moi, "-desinstaller")
}

func lancerInstalle(args ...string) error {
	c := commandeCachee(cheminInstalle(), append([]string{"-remplace"}, args...)...)
	if err := c.Start(); err != nil {
		log.Println("version installée :", err)
		return err
	}
	return c.Process.Release()
}

// enAdministrateur relance un programme après la demande « Oui / Non » de Windows, et attend sa fin.
func enAdministrateur(exe, args string) error {
	var i struct {
		Taille                    uint32
		Masque                    uint32
		Fenetre                   uintptr
		Verbe, Fichier, Args, Dos *uint16
		Affichage                 int32
		Instance                  uintptr
		Liste                     uintptr
		Classe                    *uint16
		CleClasse                 uintptr
		Raccourci                 uint32
		Icone                     uintptr
		Processus                 windows.Handle
	}
	i.Taille, i.Masque = uint32(unsafe.Sizeof(i)), 0x40|0x100 // garde le processus, attend la réponse
	i.Verbe, _ = windows.UTF16PtrFromString("runas")
	i.Fichier, _ = windows.UTF16PtrFromString(exe)
	i.Args, _ = windows.UTF16PtrFromString(args)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	envoyerSouris(entreeSouris{})
	if r, _, err := pShellExecuteEx.Call(uintptr(unsafe.Pointer(&i))); r == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("la demande de Windows a été refusée")
		}
		return fmt.Errorf("Windows refuse : %w", err)
	}
	defer windows.CloseHandle(i.Processus)
	if e, _ := windows.WaitForSingleObject(i.Processus, 120_000); e != windows.WAIT_OBJECT_0 {
		return errors.New("l'installation ne se termine pas")
	}
	var code uint32
	if err := windows.GetExitCodeProcess(i.Processus, &code); err != nil || code != 0 {
		return errors.New("l'installation a échoué")
	}
	return nil
}

// ------------------------------------------------------------------ installation (en administrateur)

func installer(parent int) error {
	moi, err := os.Executable()
	if err != nil {
		return err
	}
	exe := cheminInstalle()
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(nomService)
	if err == nil {
		arreterService(s)
	}
	if !strings.EqualFold(moi, exe) {
		brut, err := os.ReadFile(moi)
		if err != nil {
			return err
		}
		parcourirProcessus(func(nom string, pid uint32) bool {
			if nom == "telecommandepc.exe" && int(pid) != os.Getpid() && int(pid) != parent && strings.EqualFold(cheminProcessus(pid), exe) {
				if k, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid); err == nil {
					_ = windows.TerminateProcess(k, 0)
					_, _ = windows.WaitForSingleObject(k, 5000)
					windows.CloseHandle(k)
				}
			}
			return false
		})
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(exe+".nouveau", brut, 0o755); err != nil {
			return err
		}
		for i := 0; ; i++ {
			if err = os.Rename(exe+".nouveau", exe); err == nil {
				break
			} else if i == 20 {
				return err
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	if s == nil {
		s, err = m.CreateService(nomService, exe, mgr.Config{StartType: mgr.StartAutomatic, DisplayName: "Télécommande PC",
			Description: "Permet à la télécommande d'agir sur les demandes de Windows et l'écran de connexion."}, "-service")
		if err != nil {
			return err
		}
		_ = s.SetRecoveryActions([]mgr.RecoveryAction{{Type: mgr.ServiceRestart, Delay: 5 * time.Second}}, 3600)
	}
	defer s.Close()
	// Le programme change de dossier : on reporte l'autorisation du pare-feu, réseaux privés seulement.
	dir, _ := windows.GetSystemDirectory()
	netsh := filepath.Join(dir, "netsh.exe")
	_ = commandeCachee(netsh, "advfirewall", "firewall", "delete", "rule", "name=Telecommande PC").Run()
	if err := commandeCachee(netsh, "advfirewall", "firewall", "add", "rule", "name=Telecommande PC", "dir=in", "action=allow",
		"program="+exe, "profile=private", "enable=yes").Run(); err != nil {
		log.Println("pare-feu :", err)
	}
	return s.Start()
}

func desinstaller() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(nomService)
	if err != nil {
		return nil // déjà retiré
	}
	defer s.Close()
	arreterService(s)
	return s.Delete()
}

func arreterService(s *mgr.Service) {
	_, _ = s.Control(svc.Stop)
	for i := 0; i < 40; i++ {
		if q, err := s.Query(); err != nil || q.State == svc.Stopped {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// ------------------------------------------------------------------ le service

type gardien struct{}

func (gardien) Execute(_ []string, demandes <-chan svc.ChangeRequest, etat chan<- svc.Status) (bool, uint32) {
	const accepte = svc.AcceptStop | svc.AcceptShutdown
	etat <- svc.Status{State: svc.Running, Accepts: accepte}
	var enfant, groupe windows.Handle
	var session uint32
	arreter := func() {
		if enfant != 0 {
			_ = windows.TerminateProcess(enfant, 0)
			_, _ = windows.WaitForSingleObject(enfant, 3000)
			windows.CloseHandle(enfant)
			windows.CloseHandle(groupe)
			enfant, groupe = 0, 0
		}
	}
	defer arreter()
	battement := time.NewTicker(time.Second)
	defer battement.Stop()
	for {
		if enfant != 0 {
			if e, _ := windows.WaitForSingleObject(enfant, 0); e == windows.WAIT_OBJECT_0 {
				log.Println("assistant arrêté")
				arreter()
			}
		}
		// La session change à chaque ouverture ou changement de compte.
		if s := windows.WTSGetActiveConsoleSessionId(); s != session || enfant == 0 {
			arreter()
			if s != 0xFFFFFFFF && s != 0 {
				var err error
				if enfant, groupe, err = lancerAssistant(s); err != nil {
					log.Println("lancement de l'assistant :", err)
				} else {
					log.Println("assistant lancé, session", s)
				}
			}
			session = s
		}
		select {
		case d := <-demandes:
			switch d.Cmd {
			case svc.Interrogate:
				etat <- d.CurrentStatus
			case svc.Stop, svc.Shutdown:
				etat <- svc.Status{State: svc.StopPending}
				return false, 0
			}
		case <-battement.C:
		}
	}
}

func lancerAssistant(session uint32) (enfant, groupe windows.Handle, err error) {
	var j, n windows.Token
	if err = windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &j); err != nil {
		return
	}
	defer j.Close()
	if err = windows.DuplicateTokenEx(j, windows.MAXIMUM_ALLOWED, nil, windows.SecurityIdentification, windows.TokenPrimary, &n); err != nil {
		return
	}
	defer n.Close()
	if err = windows.SetTokenInformation(n, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), 4); err != nil {
		return
	}
	moi, err := os.Executable()
	if err != nil {
		return
	}
	// Si le service disparaît, Windows ferme l'assistant avec lui.
	if groupe, err = windows.CreateJobObject(nil, nil); err != nil {
		return
	}
	lim := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	lim.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(groupe, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&lim)), uint32(unsafe.Sizeof(lim))); err != nil {
		windows.CloseHandle(groupe)
		return 0, 0, err
	}
	a, _ := windows.UTF16PtrFromString(moi)
	l, _ := windows.UTF16PtrFromString(`"` + moi + `" -assistant`)
	b, _ := windows.UTF16PtrFromString(`winsta0\default`)
	si := windows.StartupInfo{Desktop: b}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if err = windows.CreateProcessAsUser(n, a, l, nil, nil, false, windows.CREATE_NO_WINDOW, nil, nil, &si, &pi); err != nil {
		windows.CloseHandle(groupe)
		return 0, 0, err
	}
	windows.CloseHandle(pi.Thread)
	if err := windows.AssignProcessToJobObject(groupe, pi.Process); err != nil {
		log.Println("groupe :", err)
	}
	return pi.Process, groupe, nil
}

// modeSpecial : rôles sans interface. Rend faux pour un lancement ordinaire.
func modeSpecial(role string, parent int) bool {
	noter := func(nom string) {
		if f, err := os.Create(filepath.Join(filepath.Dir(cheminInstalle()), nom)); err == nil {
			log.SetOutput(f)
		}
	}
	var err error
	switch role {
	case "service":
		noter("service.txt")
		err = svc.Run(nomService, gardien{})
	case "assistant":
		noter("assistant.txt")
		err = assistant()
	case "installer":
		if err = installer(parent); err != nil {
			fatal("L'installation n'a pas pu se faire : " + err.Error())
		}
	case "desinstaller":
		if err = desinstaller(); err != nil {
			fatal("Le service n'a pas pu être retiré : " + err.Error())
		}
	default:
		return false
	}
	if err != nil {
		log.Println(err)
		os.Exit(1)
	}
	return true
}

// passerParInstallation : une nouvelle version lancée depuis un autre dossier met à jour celle du service.
func serviceAilleurs() bool { return !estInstalle() && serviceInstalle() }

func passerParInstallation() bool {
	if !serviceAilleurs() {
		return false
	}
	moi, err := os.Executable()
	if err != nil {
		return false
	}
	if err := enAdministrateur(moi, "-installer"); err != nil {
		log.Println("mise à jour du service :", err)
		return false
	}
	return lancerInstalle() == nil
}
