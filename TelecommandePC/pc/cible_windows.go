package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Le repère rond affiché sur l'écran pendant la calibration du curseur. Il laisse passer les clics.

var (
	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pGetMessage       = user32.NewProc("GetMessageW")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pBeginPaint       = user32.NewProc("BeginPaint")
	pEndPaint         = user32.NewProc("EndPaint")
	pSetLayered       = user32.NewProc("SetLayeredWindowAttributes")
	pCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	pCreatePen        = gdi32.NewProc("CreatePen")
	pEllipse          = gdi32.NewProc("Ellipse")
	pFillRect         = user32.NewProc("FillRect")
)

const tailleCible = 180

type cible struct{ h uintptr }

type classeFen struct {
	Taille, Style                  uint32
	Proc                           uintptr
	Plus1, Plus2                   int32
	Instance, Icone, Curseur, Fond uintptr
	Menu, Nom                      *uint16
	PetiteIcone                    uintptr
}

func nouvelleCible() *cible {
	c := &cible{}
	pret := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		nom, _ := windows.UTF16PtrFromString("TelecommandeCible")
		k := classeFen{Nom: nom, Proc: syscall.NewCallback(procCible)}
		k.Taille = uint32(unsafe.Sizeof(k))
		pRegisterClassEx.Call(uintptr(unsafe.Pointer(&k)))
		// toujours devant, transparente aux clics, absente de la barre des tâches, ne prend pas le focus
		c.h, _, _ = pCreateWindowEx.Call(0x8|0x20|0x80|0x80000|0x08000000, uintptr(unsafe.Pointer(nom)), 0, 0x80000000,
			0, 0, tailleCible, tailleCible, 0, 0, 0, 0)
		pSetLayered.Call(c.h, 0x00010203, 0, 1) // cette couleur devient transparente
		close(pret)
		var m [64]byte
		for {
			if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m[0])), 0, 0, 0); int32(r) <= 0 {
				return
			}
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m[0])))
		}
	}()
	<-pret
	return c
}

func procCible(h, m, w, l uintptr) uintptr {
	if m != 0xF { // WM_PAINT
		r, _, _ := pDefWindowProc.Call(h, m, w, l)
		return r
	}
	var ps [128]byte
	dc, _, _ := pBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps[0])))
	fond, _, _ := pCreateSolidBrush.Call(0x00010203)
	z := rect{0, 0, tailleCible, tailleCible}
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&z)), fond)
	pDeleteObject.Call(fond)
	rond := func(marge int, couleur uintptr) {
		b, _, _ := pCreateSolidBrush.Call(couleur)
		s, _, _ := pCreatePen.Call(0, 1, couleur)
		ab, _, _ := pSelectObject.Call(dc, b)
		as, _, _ := pSelectObject.Call(dc, s)
		f := uintptr(tailleCible - marge)
		pEllipse.Call(dc, uintptr(marge), uintptr(marge), f, f)
		pSelectObject.Call(dc, ab)
		pSelectObject.Call(dc, as)
		pDeleteObject.Call(b)
		pDeleteObject.Call(s)
	}
	rond(2, 0x00FFFFFF)
	rond(12, 0x002B2BE8) // rouge (format BGR)
	rond(40, 0x00FFFFFF)
	rond(66, 0x002B2BE8)
	pEndPaint.Call(h, uintptr(unsafe.Pointer(&ps[0])))
	return 0
}

func (p *pc) MontrerCible(x, y int) {
	pSetWindowPos.Call(p.cible.h, ^uintptr(0), uintptr(x-tailleCible/2), uintptr(y-tailleCible/2), tailleCible, tailleCible, 0x10|0x40)
}

func (p *pc) CacherCible() { pShowWindowAsync.Call(p.cible.h, 0) }
