package main

import (
	"bytes"
	"errors"
)

// L'état de l'éclairage nocturne est un petit bloc binaire dans le registre. Forme (format « Bond ») :
//
//	43 42 01 00 | … 2A 06 <date, 5 octets> 2A 2B 0E <taille> | 43 42 01 00 [10 00] D0 0A 02 C6 14 <date> 00 …
//
// Les deux octets « 10 00 » sont présents seulement quand il est allumé.
var enteteBond = []byte{0x43, 0x42, 0x01, 0x00}

func nuitAllumee(d []byte) (bool, int, error) {
	if !bytes.HasPrefix(d, enteteBond) {
		return false, 0, errors.New("format inattendu")
	}
	i := bytes.Index(d[4:], enteteBond)
	if i < 1 {
		return false, 0, errors.New("format inattendu")
	}
	i += 4
	if len(d) < i+6 || int(d[i-1]) >= 0x80 || i+int(d[i-1]) > len(d) {
		return false, 0, errors.New("format inattendu")
	}
	return d[i+4] == 0x10 && d[i+5] == 0x00, i, nil
}

// eteindreNuit rend le bloc correspondant à « éteint ». La date doit avancer, sinon Windows ignore le changement.
func eteindreNuit(d []byte) ([]byte, error) {
	oui, i, err := nuitAllumee(d)
	if err != nil || !oui {
		return d, err
	}
	n := append([]byte{}, d[:i+4]...)
	n = append(n, d[i+6:]...)
	n[i-1] -= 2
	p := bytes.Index(n[:i], []byte{0x2A, 0x06})
	if p < 0 || p+7 > i {
		return nil, errors.New("format inattendu")
	}
	// date en secondes, 7 bits par octet, poids faible d'abord
	for k := p + 2; k < p+7; k++ {
		if n[k]&0x7F != 0x7F {
			n[k]++
			break
		}
		n[k] &= 0x80
	}
	return n, nil
}
