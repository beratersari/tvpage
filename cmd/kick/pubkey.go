package main

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/binary"
	"math/big"
)

func androidPublicKey(key *rsa.PublicKey) []byte {
	mod := bnLE(key.N, 256)
	rr := new(big.Int).Lsh(big.NewInt(1), 4096)
	rr.Mod(rr, key.N)
	buf := make([]byte, 524)
	binary.LittleEndian.PutUint32(buf[0:], 64)
	n0 := binary.LittleEndian.Uint32(mod[:4])
	binary.LittleEndian.PutUint32(buf[4:], -modinv32(n0))
	copy(buf[8:], mod)
	copy(buf[8+256:], bnLE(rr, 256))
	binary.LittleEndian.PutUint32(buf[8+512:], uint32(key.E))
	return buf
}

func androidPublicString(key *rsa.PublicKey, comment string) []byte {
	enc := base64.StdEncoding.EncodeToString(androidPublicKey(key))
	return []byte(enc + " " + comment + "\x00")
}

func bnLE(n *big.Int, size int) []byte {
	be := n.Bytes()
	out := make([]byte, size)
	for i := 0; i < len(be) && i < size; i++ {
		out[i] = be[len(be)-1-i]
	}
	return out
}

func modinv32(a uint32) uint32 {
	x := a
	x *= 2 - a*x
	x *= 2 - a*x
	x *= 2 - a*x
	x *= 2 - a*x
	x *= 2 - a*x
	return x
}
