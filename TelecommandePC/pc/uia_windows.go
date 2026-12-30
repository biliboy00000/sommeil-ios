package main

import (
	"fmt"
	"log"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Repère le champ de texte actif avec UI Automation (l'interface d'accessibilité de Windows), complétée
// par la présence d'un curseur de texte pour les programmes anciens.

var (
	ole32             = windows.NewLazySystemDLL("ole32.dll")
	oleaut32          = windows.NewLazySystemDLL("oleaut32.dll")
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")
	pVariantClear     = oleaut32.NewProc("VariantClear")
	pGetGUIThreadInfo = user32.NewProc("GetGUIThreadInfo")
	pClientToScreen   = user32.NewProc("ClientToScreen")

	clsidUIA = windows.GUID{Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201, Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iidUIA   = windows.GUID{Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a, Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
)

const (
	propType         = 30003
	propClasse       = 30012
	propTexteDispo   = 30040
	propValeurDispo  = 30043
	propLectureSeule = 30046
	propEditionDispo = 30149
	typeGroupe       = 50026
	typeListeEdition = 50003
	typeEdition      = 50004
	typeDocument     = 50030
)

type objetCOM struct{ vt *[128]uintptr }

func (o *objetCOM) appel(n int, a ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vt[n], append([]uintptr{uintptr(unsafe.Pointer(o))}, a...)...)
	return r
}

type variant struct {
	VT uint16
	_  [3]uint16
	V  uint64
	_  uint64
}

type uia struct {
	demandes chan chan Focus
	essai    chan func(*objetCOM) // pour les essais
}

func nouvelUIA() *uia {
	u := &uia{demandes: make(chan chan Focus), essai: make(chan func(*objetCOM))}
	go u.boucle()
	return u
}

func (u *uia) boucle() {
	runtime.LockOSThread()
	_ = windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	var a *objetCOM
	r, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidUIA)), 0, 1, uintptr(unsafe.Pointer(&iidUIA)), uintptr(unsafe.Pointer(&a)))
	if r != 0 {
		log.Printf("UI Automation indisponible : %x", r)
		a = nil
	}
	for {
		select {
		case d := <-u.demandes:
			d <- lireFocus(a)
		case f := <-u.essai:
			f(a)
		}
	}
}

func (p *pc) Focus() Focus {
	rep := make(chan Focus, 1)
	select {
	case p.accesUIA.demandes <- rep:
	case <-time.After(600 * time.Millisecond): // une app bloquée ne doit pas bloquer la télécommande
		return Focus{}
	}
	select {
	case f := <-rep:
		return f
	case <-time.After(1200 * time.Millisecond):
		return Focus{}
	}
}

func lireFocus(a *objetCOM) Focus {
	f := Focus{}
	if a != nil {
		var el *objetCOM
		if a.appel(8, uintptr(unsafe.Pointer(&el))) == 0 && el != nil { // GetFocusedElement
			defer el.appel(2)
			typ := el.entier(propType)
			var z rect
			el.appel(43, uintptr(unsafe.Pointer(&z)))
			classe := el.chaine(propClasse)
			f = Focus{X: int(z.G), Y: int(z.H), L: int(z.D - z.G), H: int(z.B - z.H)}
			f.Cle = fmt.Sprint(typ, classe, z.G, z.H)
			valeur, lecture := el.booleen(propValeurDispo), el.booleen(propLectureSeule)
			switch {
			case typ == typeEdition:
				f.Saisie = !(valeur && lecture)
			case typ == typeListeEdition:
				f.Saisie = valeur && !lecture
			case typ == typeDocument && valeur:
				f.Saisie = !lecture // une page web est un document en lecture seule
			case typ == typeDocument:
				f.Saisie = el.booleen(propTexteDispo)
			case typ == typeGroupe: // zone modifiable d'une page web (éditeurs riches)
				f.Saisie = valeur && !lecture || el.booleen(propEditionDispo)
			case classe == "TermControl":
				f.Saisie = true
			}
			if f.Saisie {
				return f
			}
		}
	}
	if g, ok := curseurTexte(); ok {
		return g
	}
	return f
}

func (o *objetCOM) lire(prop uintptr) (v variant) {
	o.appel(10, prop, uintptr(unsafe.Pointer(&v))) // GetCurrentPropertyValue
	return
}

func (o *objetCOM) entier(prop uintptr) int32 {
	if v := o.lire(prop); v.VT == 3 {
		return int32(v.V)
	}
	return 0
}

func (o *objetCOM) booleen(prop uintptr) bool {
	v := o.lire(prop)
	return v.VT == 11 && uint16(v.V) != 0
}

func (o *objetCOM) chaine(prop uintptr) string {
	v := o.lire(prop)
	if v.VT != 8 || v.V == 0 {
		return ""
	}
	s := windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&v.V)))
	pVariantClear.Call(uintptr(unsafe.Pointer(&v)))
	return s
}

type infosFil struct {
	Taille, Drap                                 uint32
	Active, Focus, Capture, Menu, Deplace, Caret uintptr
	Zone                                         rect
}

func curseurTexte() (Focus, bool) {
	h, _, _ := pGetForeground.Call()
	if h == 0 {
		return Focus{}, false
	}
	if classeFenetre(h) == "ConsoleWindowClass" {
		return Focus{Saisie: true, Cle: fmt.Sprint("console", h)}, true
	}
	fil, _, _ := pGetWindowPID.Call(h, 0)
	i := infosFil{}
	i.Taille = uint32(unsafe.Sizeof(i))
	if r, _, _ := pGetGUIThreadInfo.Call(fil, uintptr(unsafe.Pointer(&i))); r == 0 || i.Caret == 0 {
		return Focus{}, false
	}
	pt := struct{ X, Y int32 }{i.Zone.G, i.Zone.H}
	pClientToScreen.Call(i.Caret, uintptr(unsafe.Pointer(&pt)))
	var z rect
	user32.NewProc("GetWindowRect").Call(i.Caret, uintptr(unsafe.Pointer(&z)))
	return Focus{Saisie: true, Cle: fmt.Sprint("curseur", i.Caret), X: int(z.G), Y: int(z.H), L: int(z.D - z.G), H: int(z.B - z.H)}, true
}
