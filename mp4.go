package main

import (
	"encoding/binary"
)

// Identity matrix. The bottom-right term is 1.0 in 2.30 fixed point.
var unityMatrix = []byte{
	0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0x40, 0, 0, 0,
}

func be32(v uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, v)
	return b
}

func be16(v uint16) []byte {
	b := make([]byte, 2)
	binary.BigEndian.PutUint16(b, v)
	return b
}

func be64(v uint64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, v)
	return b
}

func box(typ string, parts ...[]byte) []byte {
	n := 8
	for _, p := range parts {
		n += len(p)
	}
	out := make([]byte, 0, n)
	size := make([]byte, 4)
	binary.BigEndian.PutUint32(size, uint32(n))
	out = append(out, size...)
	out = append(out, typ...)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func fullBox(typ string, version byte, flags uint32, payload []byte) []byte {
	head := []byte{version, byte(flags >> 16), byte(flags >> 8), byte(flags)}
	return box(typ, head, payload)
}

func avcC(sps, pps []byte) []byte {
	buf := []byte{
		1,
		sps[1], sps[2], sps[3],
		0xff,
		0xe1,
	}
	buf = append(buf, be16(uint16(len(sps)))...)
	buf = append(buf, sps...)
	buf = append(buf, 1)
	buf = append(buf, be16(uint16(len(pps)))...)
	buf = append(buf, pps...)
	return box("avcC", buf)
}

func avc1Entry(width, height int, sps, pps []byte) []byte {
	buf := make([]byte, 78)
	buf[6] = 0
	buf[7] = 1
	binary.BigEndian.PutUint16(buf[24:26], uint16(width))
	binary.BigEndian.PutUint16(buf[26:28], uint16(height))
	binary.BigEndian.PutUint32(buf[28:32], 0x00480000)
	binary.BigEndian.PutUint32(buf[32:36], 0x00480000)
	binary.BigEndian.PutUint16(buf[40:42], 1)
	binary.BigEndian.PutUint16(buf[74:76], 0x0018)
	binary.BigEndian.PutUint16(buf[76:78], 0xffff)
	entry := append(buf, avcC(sps, pps)...)
	size := make([]byte, 4)
	binary.BigEndian.PutUint32(size, uint32(8+len(entry)))
	return append(append(size, []byte("avc1")...), entry...)
}

func initSegment(width, height int, sps, pps []byte) []byte {
	ftyp := box("ftyp", []byte("isom"), be32(0), []byte("isomiso5avc1dash"))
	mvhd := fullBox("mvhd", 0, 0, concat(
		be32(0), be32(0), be32(1000), be32(0),
		be32(0x00010000), be16(0x0100), []byte{0, 0},
		make([]byte, 8),
		unityMatrix,
		make([]byte, 24),
		be32(2),
	))
	tkhd := fullBox("tkhd", 0, 3, concat(
		be32(0), be32(0), be32(1), be32(0), be32(0),
		make([]byte, 8),
		be16(0), be16(0),
		be16(0), be16(0),
		unityMatrix,
		be32(uint32(width)<<16), be32(uint32(height)<<16),
	))
	mdhd := fullBox("mdhd", 0, 0, concat(
		be32(0), be32(0), be32(1000), be32(0),
		[]byte{0x55, 0xc4, 0, 0},
	))
	hdlr := fullBox("hdlr", 0, 0, concat(
		be32(0), []byte("vide"), make([]byte, 12), []byte("VideoHandler\x00"),
	))
	vmhd := fullBox("vmhd", 0, 1, []byte{0, 0, 0, 0, 0, 0, 0, 0})
	dref := fullBox("dref", 0, 0, concat(be32(1), fullBox("url ", 0, 1, nil)))
	dinf := box("dinf", dref)
	stsd := fullBox("stsd", 0, 0, concat(be32(1), avc1Entry(width, height, sps, pps)))
	stts := fullBox("stts", 0, 0, be32(0))
	stsc := fullBox("stsc", 0, 0, be32(0))
	stsz := fullBox("stsz", 0, 0, concat(be32(0), be32(0)))
	stco := fullBox("stco", 0, 0, be32(0))
	stbl := box("stbl", stsd, stts, stsc, stsz, stco)
	minf := box("minf", vmhd, dinf, stbl)
	mdia := box("mdia", mdhd, hdlr, minf)
	trak := box("trak", tkhd, mdia)
	trex := fullBox("trex", 0, 0, concat(be32(1), be32(1), be32(0), be32(0), be32(0)))
	mvex := box("mvex", trex)
	moov := box("moov", mvhd, trak, mvex)
	return concat(ftyp, moov)
}

func mediaFragment(seq uint32, dts uint64, duration uint32, sample []byte, key bool) []byte {
	flags := uint32(0x01010000)
	if key {
		flags = 0x02000000
	}
	trunPayload := concat(
		be32(1),
		be32(0),
		be32(duration),
		be32(uint32(len(sample))),
		be32(flags),
	)
	trun := fullBox("trun", 0, 0x000701, trunPayload)
	tfhd := fullBox("tfhd", 0, 0x020000, be32(1))
	tfdt := fullBox("tfdt", 1, 0, be64(dts))
	traf := box("traf", tfhd, tfdt, trun)
	mfhd := fullBox("mfhd", 0, 0, be32(seq))
	moof := box("moof", mfhd, traf)
	dataOff := uint32(len(moof) + 8)
	binary.BigEndian.PutUint32(trunPayload[4:8], dataOff)
	trun = fullBox("trun", 0, 0x000701, trunPayload)
	traf = box("traf", tfhd, tfdt, trun)
	moof = box("moof", mfhd, traf)
	mdat := box("mdat", sample)
	return concat(moof, mdat)
}

func sampleFromNALs(nals [][]byte) []byte {
	var out []byte
	for _, nal := range nals {
		if len(nal) == 0 {
			continue
		}
		t := nalType(nal)
		if t == 7 || t == 8 || t == 9 {
			continue
		}
		out = append(out, be32(uint32(len(nal)))...)
		out = append(out, nal...)
	}
	return out
}

func concat(parts ...[]byte) []byte {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]byte, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
