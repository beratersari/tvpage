package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"testing"
)

func TestAnnexBSplit(t *testing.T) {
	raw := []byte{0, 0, 0, 1, 0x67, 0x42, 0, 0, 0, 1, 0x68, 0xce, 0, 0, 0, 1, 0x65, 0x88}
	got := splitNALs(raw)
	if len(got) != 3 {
		t.Fatalf("nal count %d", len(got))
	}
	if nalType(got[0]) != 7 || nalType(got[1]) != 8 || nalType(got[2]) != 5 {
		t.Fatalf("types %d %d %d", nalType(got[0]), nalType(got[1]), nalType(got[2]))
	}
}

func TestParseWMOverride(t *testing.T) {
	w, h := parseWM("Physical size: 3840x2160\nOverride size: 1920x1080\n")
	if w != 1920 || h != 1080 {
		t.Fatalf("%d x %d", w, h)
	}
}

func TestMediaFragmentOffset(t *testing.T) {
	sample := []byte{0, 0, 0, 4, 0x65, 0x88, 0x84, 0x00}
	frag := mediaFragment(1, 0, 50, sample, true)
	moofSize := binary.BigEndian.Uint32(frag[:4])
	if moofSize >= uint32(len(frag)) || string(frag[4:8]) != "moof" {
		t.Fatalf("moof")
	}
	if uint32(len(frag))-moofSize < 8 || string(frag[moofSize+4:moofSize+8]) != "mdat" {
		t.Fatalf("mdat")
	}
	off := findTrunDataOffset(t, frag[:moofSize])
	if off != moofSize+8 {
		t.Fatalf("data offset %d want %d", off, moofSize+8)
	}
	start := int(off)
	if !bytes.Equal(frag[start:start+len(sample)], sample) {
		t.Fatal("sample bytes")
	}
}

func findTrunDataOffset(t *testing.T, moof []byte) uint32 {
	t.Helper()
	found, off := walkTrun(moof)
	if !found {
		t.Fatal("trun missing")
	}
	return off
}

func walkTrun(b []byte) (bool, uint32) {
	for len(b) >= 8 {
		n := binary.BigEndian.Uint32(b[:4])
		if n < 8 || int(n) > len(b) {
			return false, 0
		}
		typ := string(b[4:8])
		body := b[8:n]
		if typ == "trun" && len(body) >= 12 {
			return true, binary.BigEndian.Uint32(body[8:12])
		}
		if typ == "moof" || typ == "traf" {
			if ok, off := walkTrun(body); ok {
				return true, off
			}
		}
		b = b[n:]
	}
	return false, 0
}

func TestTkhdMatrixSize(t *testing.T) {
	sps := []byte{0x67, 0x42, 0x00, 0x1e}
	pps := []byte{0x68, 0xce, 0x38, 0x80}
	init := initSegment(320, 240, sps, pps)
	if !bytes.Contains(init, []byte("tkhd")) {
		t.Fatal("tkhd")
	}
	// version 0 tkhd payload is 80 bytes plus the 4-byte fullbox header.
	i := bytes.Index(init, []byte("tkhd"))
	size := binary.BigEndian.Uint32(init[i-4 : i])
	if size != 92 {
		t.Fatalf("tkhd box size %d", size)
	}
}

func TestMuxFromEncoder(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	src := dir + "/in.h264"
	cmd := exec.Command("ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=10:duration=0.4",
		"-c:v", "libx264", "-profile:v", "high", "-pix_fmt", "yuv420p",
		"-x264-params", "keyint=1:aud=1", "-f", "h264", src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	var asm auAsm
	var units [][][]byte
	for _, nal := range splitNALs(raw) {
		if au := asm.push(nal); au != nil {
			units = append(units, au)
		}
	}
	if au := asm.flush(); au != nil {
		units = append(units, au)
	}
	if len(units) < 2 {
		t.Fatalf("access units %d", len(units))
	}
	var sps, pps []byte
	for _, au := range units {
		for _, nal := range au {
			if nalType(nal) == 7 {
				sps = nal
			}
			if nalType(nal) == 8 {
				pps = nal
			}
		}
	}
	w, h, codecs, ok := parseSPS(sps)
	if !ok {
		t.Fatalf("sps parse %x", sps)
	}
	if w != 320 || h != 240 {
		t.Fatalf("parsed %dx%d codecs %s sps %x", w, h, codecs, sps)
	}
	var file []byte
	file = append(file, initSegment(w, h, sps, pps)...)
	var dts uint64
	seq := uint32(0)
	for _, au := range units {
		sample := sampleFromNALs(au)
		if len(sample) == 0 {
			continue
		}
		key := false
		for _, nal := range au {
			if nalType(nal) == 5 {
				key = true
			}
		}
		seq++
		file = append(file, mediaFragment(seq, dts, 100, sample, key)...)
		dts += 100
	}
	mp4 := dir + "/out.mp4"
	if err := os.WriteFile(mp4, file, 0644); err != nil {
		t.Fatal(err)
	}
	probe := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,codec_name", "-of", "csv=p=0", mp4)
	pout, err := probe.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(pout))
	}
	if !bytes.Contains(pout, []byte("320,240")) && !bytes.Contains(pout, []byte("320,240\n")) {
		t.Fatalf("ffprobe %q", pout)
	}
	png := dir + "/frame.png"
	dec := exec.Command("ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-i", mp4, "-frames:v", "1", png)
	if out, err := dec.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	st, err := os.Stat(png)
	if err != nil || st.Size() < 1000 {
		t.Fatalf("png %v", st)
	}
}
