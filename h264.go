package main

import "bytes"

type annexB struct {
	buf []byte
}

func (a *annexB) push(chunk []byte) [][]byte {
	a.buf = append(a.buf, chunk...)
	return a.take(false)
}

func (a *annexB) flush() [][]byte {
	return a.take(true)
}

func (a *annexB) take(flush bool) [][]byte {
	var nals [][]byte
	for {
		start, sc := findStart(a.buf)
		if start < 0 {
			if flush && len(a.buf) > 0 {
				nal := trimNAL(a.buf)
				a.buf = nil
				if len(nal) > 0 {
					nals = append(nals, nal)
				}
			}
			return nals
		}
		nextRel, nextSC := findStart(a.buf[start+sc:])
		if nextRel < 0 {
			if !flush {
				if start > 0 {
					a.buf = append([]byte(nil), a.buf[start:]...)
				}
				return nals
			}
			nal := trimNAL(a.buf[start+sc:])
			a.buf = nil
			if len(nal) > 0 {
				nals = append(nals, nal)
			}
			return nals
		}
		nal := trimNAL(a.buf[start+sc : start+sc+nextRel])
		a.buf = a.buf[start+sc+nextRel:]
		if len(nal) > 0 {
			nals = append(nals, nal)
		}
		_ = nextSC
	}
}

func findStart(b []byte) (int, int) {
	for i := 0; i+3 <= len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			return i, 3
		}
		if i+4 <= len(b) && b[i] == 0 && b[i+1] == 0 && b[i+2] == 0 && b[i+3] == 1 {
			return i, 4
		}
	}
	return -1, 0
}

func trimNAL(b []byte) []byte {
	b = bytes.TrimRight(b, "\x00")
	if len(b) == 0 {
		return nil
	}
	return append([]byte(nil), b...)
}

func nalType(nal []byte) byte {
	if len(nal) == 0 {
		return 0
	}
	return nal[0] & 0x1f
}

type bitReader struct {
	data []byte
	bit  int
}

func (b *bitReader) u(n int) uint {
	var v uint
	for i := 0; i < n; i++ {
		v <<= 1
		pos := b.bit / 8
		if pos < len(b.data) && (b.data[pos]>>(7-uint(b.bit%8)))&1 == 1 {
			v |= 1
		}
		b.bit++
	}
	return v
}

func (b *bitReader) ue() uint {
	zeros := 0
	for b.u(1) == 0 && zeros < 32 {
		zeros++
	}
	if zeros == 0 {
		return 0
	}
	return (1 << uint(zeros)) - 1 + b.u(zeros)
}

func (b *bitReader) se() int {
	v := b.ue()
	if v&1 == 0 {
		return -int(v / 2)
	}
	return int((v + 1) / 2)
}

func stripEPB(nal []byte) []byte {
	if len(nal) < 2 {
		return nal
	}
	out := make([]byte, 0, len(nal))
	out = append(out, nal[0])
	zeros := 0
	for i := 1; i < len(nal); i++ {
		if zeros == 2 && nal[i] == 3 {
			zeros = 0
			continue
		}
		out = append(out, nal[i])
		if nal[i] == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}
	return out
}

func parseSPS(nal []byte) (width, height int, codecs string, ok bool) {
	raw := stripEPB(nal)
	if len(raw) < 4 {
		return 0, 0, "", false
	}
	codecs = "avc1." + hexByte(raw[1]) + hexByte(raw[2]) + hexByte(raw[3])
	br := &bitReader{data: raw[1:]}
	profile := br.u(8)
	_ = br.u(8)
	_ = br.u(8)
	_ = br.ue()
	if profile == 100 || profile == 110 || profile == 122 || profile == 244 || profile == 44 || profile == 83 || profile == 86 || profile == 118 || profile == 128 || profile == 138 || profile == 139 || profile == 134 || profile == 135 {
		chroma := br.ue()
		if chroma == 3 {
			_ = br.u(1)
		}
		_ = br.ue()
		_ = br.ue()
		_ = br.u(1)
		if br.u(1) == 1 {
			n := 8
			if chroma == 3 {
				n = 12
			}
			for i := 0; i < n; i++ {
				if br.u(1) == 1 {
					size := 16
					if i >= 6 {
						size = 64
					}
					last, next := 8, 8
					for j := 0; j < size; j++ {
						delta := br.se()
						next = (last + delta + 256) % 256
						if next != 0 {
							last = next
						}
					}
				}
			}
		}
	}
	_ = br.ue()
	poc := br.ue()
	if poc == 0 {
		_ = br.ue()
	} else if poc == 1 {
		_ = br.u(1)
		_ = br.se()
		_ = br.se()
		n := int(br.ue())
		for i := 0; i < n; i++ {
			_ = br.se()
		}
	}
	_ = br.ue()
	_ = br.u(1)
	wMbs := int(br.ue()) + 1
	hUnits := int(br.ue()) + 1
	frameOnly := br.u(1) == 1
	if !frameOnly {
		_ = br.u(1)
	}
	_ = br.u(1)
	width = wMbs * 16
	height = hUnits * 16
	if !frameOnly {
		height *= 2
	}
	if br.u(1) == 1 {
		left := int(br.ue())
		right := int(br.ue())
		top := int(br.ue())
		bottom := int(br.ue())
		width -= (left + right) * 2
		height -= (top + bottom) * 2
	}
	if width <= 0 || height <= 0 {
		return 0, 0, codecs, false
	}
	return width, height, codecs, true
}

func hexByte(b byte) string {
	const hexdigits = "0123456789ABCDEF"
	return string([]byte{hexdigits[b>>4], hexdigits[b&0x0f]})
}
