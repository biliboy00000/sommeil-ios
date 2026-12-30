package main

import (
	"errors"
	"runtime"
	"unsafe"
)

var (
	pGetDC              = user32.NewProc("GetDC")
	pReleaseDC          = user32.NewProc("ReleaseDC")
	pGetCursorInfo      = user32.NewProc("GetCursorInfo")
	pGetIconInfo        = user32.NewProc("GetIconInfo")
	pDrawIconEx         = user32.NewProc("DrawIconEx")
	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pGdiFlush           = gdi32.NewProc("GdiFlush")
)

type enteteBitmap struct {
	Taille       uint32
	L, H         int32
	Plans, Bits  uint16
	Compression  uint32
	TailleImage  uint32
	PX, PY       int32
	Util, Import uint32
}

type infosCurseur struct {
	Taille  uint32
	Drap    uint32
	Curseur uintptr
	X, Y    int32
}

type infosIcone struct {
	Icone           int32
	XC, YC          uint32
	Masque, Couleur uintptr
}

// surfaceGDI garde le bitmap d'une image à l'autre tant que la taille ne change pas.
type surfaceGDI struct {
	dc, bmp uintptr
	pix     unsafe.Pointer
	l, h    int
}

func (s *surfaceGDI) preparer(l, h int) error {
	if s.bmp != 0 && s.l == l && s.h == h {
		return nil
	}
	if s.bmp != 0 {
		pDeleteDC.Call(s.dc)
		pDeleteObject.Call(s.bmp)
		*s = surfaceGDI{}
	}
	dc, _, _ := pCreateCompatibleDC.Call(0)
	if dc == 0 {
		return errors.New("capture impossible")
	}
	e := enteteBitmap{L: int32(l), H: -int32(h), Plans: 1, Bits: 32}
	e.Taille = uint32(unsafe.Sizeof(e))
	var pix unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&e)), 0, uintptr(unsafe.Pointer(&pix)), 0, 0)
	if bmp == 0 || pix == nil {
		pDeleteDC.Call(dc)
		return errors.New("capture impossible")
	}
	pSelectObject.Call(dc, bmp)
	*s = surfaceGDI{dc: dc, bmp: bmp, pix: pix, l: l, h: h}
	return nil
}

func (p *pc) Capturer(c *Capture, x, y, l, h int) error {
	if p.relais.lien() != nil && p.Verrouille() { // demande de Windows ou écran de connexion
		var r Capture
		if err := p.relais.appel("Capturer", Zone{x, y, l, h}, &r); err != nil {
			return err
		}
		*c = r
		return nil
	}
	p.capture.Lock()
	defer p.capture.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := p.gdi.preparer(l, h); err != nil {
		return err
	}
	ecran, _, _ := pGetDC.Call(0)
	if ecran == 0 {
		return errors.New("écran indisponible")
	}
	defer pReleaseDC.Call(0, ecran)
	if r, _, _ := pBitBlt.Call(p.gdi.dc, 0, 0, uintptr(l), uintptr(h), ecran, uintptr(x), uintptr(y), 0x00CC0020); r == 0 {
		return errors.New("PC verrouillé")
	}
	ci := infosCurseur{}
	ci.Taille = uint32(unsafe.Sizeof(ci))
	if r, _, _ := pGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); r != 0 && ci.Drap&1 != 0 && ci.Curseur != 0 {
		var ii infosIcone
		if r, _, _ := pGetIconInfo.Call(ci.Curseur, uintptr(unsafe.Pointer(&ii))); r != 0 {
			cx, cy := int(ci.X)-int(ii.XC)-x, int(ci.Y)-int(ii.YC)-y
			pDrawIconEx.Call(p.gdi.dc, uintptr(cx), uintptr(cy), ci.Curseur, 0, 0, 0, 0, 3)
			pDeleteObject.Call(ii.Masque)
			if ii.Couleur != 0 {
				pDeleteObject.Call(ii.Couleur)
			}
		}
	}
	pGdiFlush.Call()
	n := l * h * 4
	if len(c.Pix) != n {
		c.Pix = make([]byte, n)
	}
	c.L, c.H = l, h
	copy(c.Pix, unsafe.Slice((*byte)(p.gdi.pix), n))
	return nil
}
