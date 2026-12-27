package main

import (
	"strings"
	"testing"
)

func TestSwipeDuration(t *testing.T) {
	cases := []struct {
		in   int
		want string
	}{
		{0, "160"},
		{-20, "160"},
		{50, "80"},
		{80, "80"},
		{280, "280"},
		{900, "900"},
		{5000, "900"},
	}
	for _, tc := range cases {
		if got := swipeDuration(tc.in); got != tc.want {
			t.Errorf("swipeDuration(%d) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestEncodeInputText(t *testing.T) {
	cases := []string{
		"merhaba",
		"a b",
		"100%",
		"100% off",
		"%s",
		"%%",
		"çağrı",
		"aşk",
		"hello%s",
		" ",
		"a;b",
	}
	for _, in := range cases {
		parts := encodeInputText(in)
		if got := expandInputParts(parts); got != in {
			t.Errorf("encode %q parts %#v expanded %q", in, parts, got)
		}
	}
	if got := expandInputParts(encodeInputText("a\nb\x00c$d")); got != "abcd" {
		t.Errorf("dropped controls/dollar: %q", got)
	}
	if encodeInputText("\n\t") != nil {
		t.Fatal("only controls should produce no text")
	}
	got := expandInputParts(encodeInputText(strings.Repeat("x", 60)))
	if len(got) != 48 {
		t.Fatalf("cap len %d", len(got))
	}
}

func TestAllowedKey(t *testing.T) {
	for _, c := range []int{3, 4, 19, 20, 21, 22, 23, 24, 25, 61, 66, 67} {
		if !allowedKey(c) {
			t.Errorf("key %d should be allowed", c)
		}
	}
	for _, c := range []int{0, 1, 7, 26, 62, 111, 112, 223, 224} {
		if allowedKey(c) {
			t.Errorf("key %d should be blocked", c)
		}
	}
}

func TestWakeTurnsScreenOnOnly(t *testing.T) {
	got := wakeInput()
	if len(got) != 2 || got[0] != "keyevent" || got[1] != "224" {
		t.Fatalf("wake %v", got)
	}
}

func TestScreenPowerToggle(t *testing.T) {
	if got := powerKey(true); len(got) != 2 || got[1] != "223" {
		t.Fatalf("off %v", got)
	}
	if got := powerKey(false); len(got) != 2 || got[1] != "224" {
		t.Fatalf("on %v", got)
	}
	if !screenIsOn("mHolding=true\n  mWakefulness=Awake\n") {
		t.Fatal("awake")
	}
	if !screenIsOn("mWakefulness=Dreaming") {
		t.Fatal("dream")
	}
	if screenIsOn("mWakefulness=Asleep") || screenIsOn("mWakefulness=Dozing") || screenIsOn("") {
		t.Fatal("off states")
	}
}

func expandInputParts(parts []string) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(androidInputExpand(p))
	}
	return b.String()
}

// androidInputExpand matches InputShellCommand.sendText on this TV.
func androidInputExpand(s string) string {
	buf := []rune(s)
	escape := false
	for i := 0; i < len(buf); i++ {
		if escape {
			escape = false
			if buf[i] == 's' {
				buf[i] = ' '
				buf = append(buf[:i-1], buf[i:]...)
				i--
			}
		}
		if i < len(buf) && buf[i] == '%' {
			escape = true
		}
	}
	return string(buf)
}
