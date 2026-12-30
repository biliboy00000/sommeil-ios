package main

import (
	"bytes"
	"hash/maphash"
	"image"
	"image/jpeg"
	"runtime"
	"sync"
)

var graine = maphash.MakeSeed()

func empreinte(b []byte) uint64 { return maphash.Bytes(graine, b) }

// reduire met l'image à la largeur voulue (jamais agrandie) par moyenne de surface, qui garde le texte
// lisible, et la convertit directement au format du JPEG (YCbCr 4:2:0). Réparti sur tous les cœurs.
func reduire(c *Capture, largeur int) *image.YCbCr {
	dl := min(largeur, c.L) &^ 1
	if dl < 2 {
		dl = 2
	}
	dh := (c.H*dl/c.L + 1) &^ 1
	if dh < 2 {
		dh = 2
	}
	dst := image.NewYCbCr(image.Rect(0, 0, dl, dh), image.YCbCrSubsampleRatio420)
	paires := dh / 2
	n := min(runtime.GOMAXPROCS(0), paires)
	var wg sync.WaitGroup
	for k := 0; k < n; k++ {
		wg.Add(1)
		go func(debut, fin int) {
			defer wg.Done()
			somme := make([]uint32, c.L*3)
			lig := [2][]uint8{make([]uint8, dl*3), make([]uint8, dl*3)}
			for p := debut; p < fin; p++ {
				ligneReduite(c, p*2, dl, dh, somme, lig[0])
				ligneReduite(c, p*2+1, dl, dh, somme, lig[1])
				versYCbCr(dst, p, dl, lig)
			}
		}(paires*k/n, paires*(k+1)/n)
	}
	wg.Wait()
	return dst
}

// ligneReduite calcule une ligne de sortie. Positions en 1/256 de pixel.
func ligneReduite(c *Capture, y, dl, dh int, somme []uint32, out []uint8) {
	if dl == c.L && dh == c.H {
		src := c.Pix[y*c.L*4:]
		for x := 0; x < dl; x++ {
			out[x*3], out[x*3+1], out[x*3+2] = src[x*4+2], src[x*4+1], src[x*4]
		}
		return
	}
	y0, y1 := y*c.H*256/dh, (y+1)*c.H*256/dh
	if y1 <= y0 {
		y1 = y0 + 1
	}
	clear(somme)
	for sy := y0 >> 8; sy<<8 < y1 && sy < c.H; sy++ {
		poids := uint32(min(y1, (sy+1)<<8) - max(y0, sy<<8))
		src := c.Pix[sy*c.L*4 : (sy+1)*c.L*4]
		for x := 0; x < c.L; x++ {
			s := somme[x*3 : x*3+3 : x*3+3]
			q := src[x*4 : x*4+4 : x*4+4]
			s[0] += uint32(q[2]) * poids
			s[1] += uint32(q[1]) * poids
			s[2] += uint32(q[0]) * poids
		}
	}
	hauteur := uint64(y1 - y0)
	for x := 0; x < dl; x++ {
		x0, x1 := x*c.L*256/dl, (x+1)*c.L*256/dl
		var r, g, b uint64
		for sx := x0 >> 8; sx<<8 < x1 && sx < c.L; sx++ {
			p := uint64(min(x1, (sx+1)<<8) - max(x0, sx<<8))
			r += uint64(somme[sx*3]) * p
			g += uint64(somme[sx*3+1]) * p
			b += uint64(somme[sx*3+2]) * p
		}
		surface := uint64(x1-x0) * hauteur
		out[x*3], out[x*3+1], out[x*3+2] = uint8(r/surface), uint8(g/surface), uint8(b/surface)
	}
}

func versYCbCr(dst *image.YCbCr, p, dl int, lig [2][]uint8) {
	for k := 0; k < 2; k++ {
		yy := dst.Y[(p*2+k)*dst.YStride:]
		l := lig[k]
		for x := 0; x < dl; x++ {
			r, g, b := int32(l[x*3]), int32(l[x*3+1]), int32(l[x*3+2])
			yy[x] = uint8((19595*r + 38470*g + 7471*b + 1<<15) >> 16)
		}
	}
	cb, cr := dst.Cb[p*dst.CStride:], dst.Cr[p*dst.CStride:]
	for x := 0; x < dl/2; x++ {
		var r, g, b int32
		for k := 0; k < 2; k++ {
			l := lig[k][x*6 : x*6+6]
			r += int32(l[0]) + int32(l[3])
			g += int32(l[1]) + int32(l[4])
			b += int32(l[2]) + int32(l[5])
		}
		cb[x] = borne((-11056*r - 21712*g + 32768*b + 128<<18 + 1<<17) >> 18)
		cr[x] = borne((32768*r - 27440*g - 5328*b + 128<<18 + 1<<17) >> 18)
	}
}

func borne(v int32) uint8 { return uint8(max(0, min(255, v))) }

func enJPEG(im image.Image, qualite int, entete []byte) ([]byte, error) {
	var b bytes.Buffer
	b.Grow(200_000)
	b.Write(entete)
	err := jpeg.Encode(&b, im, &jpeg.Options{Quality: qualite})
	return b.Bytes(), err
}
