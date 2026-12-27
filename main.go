package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	_ "embed"
	"github.com/gorilla/websocket"
)

//go:embed page.html
var pageHTML []byte

const (
	listenAddr = ":8080"
	jarPath    = "/data/local/tmp/scrcpy-server.jar"
	logPath    = "/data/local/tmp/tvpage.log"
)

func main() {
	signal.Ignore(syscall.SIGHUP)
	if err := setupLog(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	log.Printf("tvpage pid %d", os.Getpid())
	go serveMDNS()
	go inputWorker()

	h := newHub()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(pageHTML)
		case "/ws":
			if !originOK(r) {
				http.Error(w, "origin", http.StatusForbidden)
				return
			}
			h.serveWS(w, r)
		default:
			http.NotFound(w, r)
		}
	})

	ln, err := net.Listen("tcp4", listenAddr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("dinleniyor %s", ln.Addr())
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Fatal(srv.Serve(ln))
}

func setupLog() error {
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	if st, err := f.Stat(); err == nil && st.Size() > 1<<20 {
		_ = f.Close()
		f, err = os.OpenFile(logPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags)
	return nil
}

func originOK(r *http.Request) bool {
	raw := r.Header.Get("Origin")
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

type wsMsg struct {
	text bool
	data []byte
}

type client struct {
	ws   *websocket.Conn
	send chan wsMsg
	mu   sync.Mutex
	dead bool
	// skip drops delta frames until a keyframe. Touched only while hub.mu is held.
	skip bool
}

func (c *client) trySend(m wsMsg) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dead {
		return
	}
	select {
	case c.send <- m:
	default:
		c.dead = true
		close(c.send)
		_ = c.ws.Close()
	}
}

func (c *client) shutdown() {
	c.mu.Lock()
	if c.dead {
		c.mu.Unlock()
		return
	}
	c.dead = true
	close(c.send)
	c.mu.Unlock()
	_ = c.ws.Close()
}

func (c *client) writeLoop() {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	defer c.shutdown()
	for {
		select {
		case m, ok := <-c.send:
			if !ok {
				return
			}
			_ = c.ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
			kind := websocket.BinaryMessage
			if m.text {
				kind = websocket.TextMessage
			}
			if err := c.ws.WriteMessage(kind, m.data); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

type hub struct {
	mu        sync.Mutex
	clients   map[*client]struct{}
	cancel    context.CancelFunc
	starting  bool
	gen       int
	notBefore time.Time
	codec     []byte
	init      []byte
	gop       [][]byte
	state     codecState
}

func newHub() *hub {
	return &hub{clients: map[*client]struct{}{}}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 64 << 10,
	CheckOrigin:     func(r *http.Request) bool { return originOK(r) },
}

func (h *hub) serveWS(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws: %v", err)
		return
	}
	c := &client{ws: ws, send: make(chan wsMsg, 240)}
	go c.writeLoop()
	h.add(c)
	defer h.remove(c)
	defer c.shutdown()

	ws.SetReadLimit(4096)
	_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(90 * time.Second))
	})
	for {
		_, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
		handleInput(data)
	}
}

func (h *hub) add(c *client) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	c.skip = len(h.gop) == 0
	for _, m := range h.snapshotLocked() {
		c.trySend(m)
	}
	start := false
	if h.cancel == nil && !h.starting {
		h.starting = true
		start = true
	}
	h.mu.Unlock()
	if start {
		h.begin()
	}
}

func (h *hub) remove(c *client) {
	h.mu.Lock()
	if _, ok := h.clients[c]; !ok {
		h.mu.Unlock()
		return
	}
	delete(h.clients, c)
	if len(h.clients) != 0 {
		h.mu.Unlock()
		return
	}
	h.gen++
	gen := h.gen
	h.mu.Unlock()
	go h.delayedStop(gen)
}

func (h *hub) delayedStop(gen int) {
	time.Sleep(8 * time.Second)
	h.mu.Lock()
	if h.gen != gen || len(h.clients) != 0 || h.cancel == nil {
		h.mu.Unlock()
		return
	}
	cancel := h.cancel
	h.mu.Unlock()
	cancel()
}

func (h *hub) begin() {
	ctx, cancel := context.WithCancel(context.Background())
	h.mu.Lock()
	h.cancel = cancel
	h.starting = false
	wait := time.Until(h.notBefore)
	h.mu.Unlock()
	go func() {
		defer h.finish(ctx)
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		if err := runCapture(ctx, h); err != nil && ctx.Err() == nil {
			log.Printf("ekran: %v", err)
		}
	}()
}

func (h *hub) finish(ctx context.Context) {
	h.mu.Lock()
	h.cancel = nil
	h.codec = nil
	h.init = nil
	h.gop = nil
	h.state = codecState{}
	h.notBefore = time.Now().Add(3 * time.Second)
	var clients []*client
	crashed := ctx.Err() == nil
	if crashed {
		for c := range h.clients {
			clients = append(clients, c)
		}
	}
	h.mu.Unlock()
	if !crashed {
		return
	}
	msg := wsMsg{text: true, data: statusJSON("ekran kapandi")}
	for _, c := range clients {
		c.trySend(msg)
		c.shutdown()
	}
}

func (h *hub) snapshotLocked() []wsMsg {
	var msgs []wsMsg
	if h.codec != nil {
		msgs = append(msgs, wsMsg{text: true, data: h.codec})
	}
	if h.init != nil {
		msgs = append(msgs, wsMsg{data: h.init})
	}
	for _, g := range h.gop {
		msgs = append(msgs, wsMsg{data: g})
	}
	return msgs
}

func statusJSON(text string) []byte {
	b, err := json.Marshal(struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{Type: "status", Text: text})
	if err != nil {
		return []byte(`{"type":"status","text":"hata"}`)
	}
	return b
}

type codecState struct {
	sps, pps []byte
	init     []byte
	codec    []byte
	seq      uint32
	dts      uint64
	lastPTS  uint64
	havePTS  bool
	sawKey   bool
	caching  bool
	gopBytes int
}

func (h *hub) pushPacket(nals [][]byte, pts uint64, key, config bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var prelude []wsMsg
	changed := false
	for _, n := range nals {
		switch nalType(n) {
		case 7:
			if !bytes.Equal(h.state.sps, n) {
				h.state.sps = append([]byte(nil), n...)
				changed = true
			}
		case 8:
			if !bytes.Equal(h.state.pps, n) {
				h.state.pps = append([]byte(nil), n...)
				changed = true
			}
		}
	}
	if changed || (h.state.init == nil && len(h.state.sps) >= 4 && len(h.state.pps) > 0) {
		if len(h.state.sps) < 4 || len(h.state.pps) == 0 {
			return
		}
		w, ht, codecs, ok := parseSPS(h.state.sps)
		if !ok || w <= 0 || ht <= 0 {
			w, ht = 1280, 720
			codecs = "avc1." + hexByte(h.state.sps[1]) + hexByte(h.state.sps[2]) + hexByte(h.state.sps[3])
		}
		h.state.init = initSegment(w, ht, h.state.sps, h.state.pps)
		body, err := json.Marshal(struct {
			Type   string `json:"type"`
			Codecs string `json:"codecs"`
			W      int    `json:"w"`
			H      int    `json:"h"`
		}{Type: "codec", Codecs: codecs, W: w, H: ht})
		if err != nil {
			return
		}
		h.state.codec = body
		h.state.seq = 0
		h.state.dts = 0
		h.state.havePTS = false
		h.state.sawKey = false
		h.state.caching = false
		h.state.gopBytes = 0
		h.codec = body
		h.init = h.state.init
		h.gop = nil
		for c := range h.clients {
			c.skip = true
		}
		prelude = append(prelude, wsMsg{text: true, data: body}, wsMsg{data: h.state.init})
		log.Printf("video %dx%d %s", w, ht, codecs)
	}
	if config {
		h.sendLocked(prelude, nil, false)
		return
	}
	sample := sampleFromNALs(nals)
	if len(sample) == 0 || h.state.init == nil {
		h.sendLocked(prelude, nil, false)
		return
	}
	if !key {
		for _, n := range nals {
			if nalType(n) == 5 {
				key = true
				break
			}
		}
	}
	if !h.state.sawKey && !key {
		h.sendLocked(prelude, nil, false)
		return
	}
	dur := uint32(50)
	if h.state.havePTS && pts > h.state.lastPTS {
		d := (pts - h.state.lastPTS) / 1000
		if d < 1 {
			d = 1
		}
		if d > 200 {
			d = 50
		}
		dur = uint32(d)
	}
	h.state.lastPTS = pts
	h.state.havePTS = true
	h.state.seq++
	frag := mediaFragment(h.state.seq, h.state.dts, dur, sample, key)
	h.state.dts += uint64(dur)
	if key {
		h.state.sawKey = true
		h.state.caching = true
		h.gop = nil
		h.state.gopBytes = 0
	}
	if h.state.caching {
		h.gop = append(h.gop, frag)
		h.state.gopBytes += len(frag)
		if h.state.gopBytes > 8<<20 {
			h.gop = nil
			h.state.gopBytes = 0
			h.state.caching = false
		}
	}
	h.sendLocked(prelude, frag, key)
}

func (h *hub) sendLocked(prelude []wsMsg, frag []byte, key bool) {
	if len(prelude) == 0 && len(frag) == 0 {
		return
	}
	for c := range h.clients {
		for _, m := range prelude {
			c.trySend(m)
		}
		if len(frag) == 0 {
			continue
		}
		if c.skip && !key {
			continue
		}
		if key {
			c.skip = false
		}
		c.trySend(wsMsg{data: frag})
	}
}

func runCapture(ctx context.Context, h *hub) error {
	killScrcpy()
	time.Sleep(200 * time.Millisecond)
	pr, pw := io.Pipe()
	cmd, err := startScrcpy(pw)
	if err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return err
	}
	go logLines(pr)
	defer func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = cmd.Process.Kill()
		}
		_ = pw.Close()
		_ = cmd.Wait()
	}()

	var conn net.Conn
	deadline := time.Now().Add(8 * time.Second)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return errors.New("scrcpy soketi acilmadi")
		}
		conn, err = net.DialTimeout("unix", "@scrcpy", 300*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer conn.Close()
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	return readVideo(ctx, conn, h)
}

func startScrcpy(stderr io.Writer) (*exec.Cmd, error) {
	args := []string{
		"/",
		"com.genymobile.scrcpy.Server",
		"5.2",
		"log_level=info",
		"video=true",
		"audio=false",
		"control=false",
		"tunnel_forward=true",
		"send_device_meta=false",
		"send_frame_meta=true",
		"send_dummy_byte=false",
		"send_stream_meta=false",
		"raw_stream=false",
		"cleanup=false",
		"power_on=false",
		"stay_awake=false",
		"max_size=1280",
		"max_fps=20",
		"video_bit_rate=2000000",
		"video_codec=h264",
		"video_codec_options=i-frame-interval:int=1",
	}
	cmd := exec.Command("/system/bin/app_process", args...)
	cmd.Env = append(os.Environ(), "CLASSPATH="+jarPath)
	cmd.Stdout = stderr
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	log.Printf("scrcpy pid %d", cmd.Process.Pid)
	return cmd, nil
}

func logLines(r io.Reader) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 4096), 256*1024)
	for s.Scan() {
		log.Printf("scrcpy: %s", s.Text())
	}
}

func killScrcpy() {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	self := os.Getpid()
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		buf, err := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		if err != nil {
			continue
		}
		if bytes.Contains(buf, []byte("com.genymobile.scrcpy.Server")) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

func readVideo(ctx context.Context, conn net.Conn, h *hub) error {
	r := bufio.NewReaderSize(conn, 256*1024)
	peek, err := r.Peek(4)
	if err != nil {
		return err
	}
	if isAnnexB(peek) {
		log.Printf("ham h264 akisi")
		return readRaw(ctx, r, h)
	}
	return readFramed(ctx, r, h)
}

func isAnnexB(b []byte) bool {
	return len(b) >= 4 && b[0] == 0 && b[1] == 0 && (b[2] == 1 || (b[2] == 0 && b[3] == 1))
}

func readFramed(ctx context.Context, r *bufio.Reader, h *hub) error {
	hdr := make([]byte, 12)
	logged := false
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := io.ReadFull(r, hdr); err != nil {
			return err
		}
		word := binary.BigEndian.Uint64(hdr[:8])
		size := binary.BigEndian.Uint32(hdr[8:12])
		if size > 8<<20 {
			return fmt.Errorf("kare cok buyuk: %d", size)
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(r, data); err != nil {
			return err
		}
		config := word&(1<<63) != 0
		key := !config && word&(1<<62) != 0
		pts := word &^ (3 << 62)
		if !logged {
			n := 8
			if len(data) < n {
				n = len(data)
			}
			log.Printf("ilk paket config=%v key=%v boyut=%d bas=%x", config, key, size, data[:n])
			logged = true
		}
		h.pushPacket(splitNALs(data), pts, key, config)
	}
}

func readRaw(ctx context.Context, r *bufio.Reader, h *hub) error {
	var asm auAsm
	dec := annexB{}
	buf := make([]byte, 32*1024)
	var pts uint64
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := r.Read(buf)
		if n > 0 {
			for _, nal := range dec.push(buf[:n]) {
				if au := asm.push(nal); au != nil {
					h.pushPacket(au, pts, false, false)
					pts += 50000
				}
			}
		}
		if err != nil {
			if au := asm.flush(); au != nil {
				h.pushPacket(au, pts, false, false)
			}
			return err
		}
	}
}

func splitNALs(data []byte) [][]byte {
	dec := annexB{}
	nals := dec.push(data)
	return append(nals, dec.flush()...)
}

type auAsm struct {
	cur [][]byte
	vcl bool
}

func (a *auAsm) push(nal []byte) [][]byte {
	t := nalType(nal)
	var done [][]byte
	if (t == 9 || (t >= 1 && t <= 5)) && a.vcl {
		done = a.cur
		a.cur = nil
		a.vcl = false
	}
	a.cur = append(a.cur, nal)
	if t >= 1 && t <= 5 {
		a.vcl = true
	}
	return done
}

func (a *auAsm) flush() [][]byte {
	if !a.vcl {
		return nil
	}
	done := a.cur
	a.cur = nil
	a.vcl = false
	return done
}

var (
	screenMu sync.Mutex
	screenW  int
	screenH  int
	screenAt time.Time
	inputCh  = make(chan []string, 64)
)

func handleInput(data []byte) {
	var msg struct {
		Type string  `json:"type"`
		X    float64 `json:"x"`
		Y    float64 `json:"y"`
		X1   float64 `json:"x1"`
		Y1   float64 `json:"y1"`
		X2   float64 `json:"x2"`
		Y2   float64 `json:"y2"`
		Ms   int     `json:"ms"`
		Code int     `json:"code"`
		Text string  `json:"text"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return
	}
	switch msg.Type {
	case "tap":
		x, y, ok := screenPoint(msg.X, msg.Y)
		if !ok {
			return
		}
		enqueueInput("tap", strconv.Itoa(x), strconv.Itoa(y))
	case "swipe":
		x1, y1, ok1 := screenPoint(msg.X1, msg.Y1)
		x2, y2, ok2 := screenPoint(msg.X2, msg.Y2)
		if !ok1 || !ok2 {
			return
		}
		enqueueInput("swipe", strconv.Itoa(x1), strconv.Itoa(y1), strconv.Itoa(x2), strconv.Itoa(y2), swipeDuration(msg.Ms))
	case "key":
		if !allowedKey(msg.Code) {
			return
		}
		enqueueInput("keyevent", strconv.Itoa(msg.Code))
	case "text":
		for _, part := range encodeInputText(msg.Text) {
			enqueueInput("text", part)
		}
	case "wake":
		enqueueInput(wakeInput()...)
	case "power":
		enqueueInput(powerInput()...)
	}
}

func enqueueInput(args ...string) {
	if len(args) == 0 {
		return
	}
	job := make([]string, len(args))
	copy(job, args)
	select {
	case inputCh <- job:
		return
	default:
	}
	select {
	case <-inputCh:
	default:
	}
	select {
	case inputCh <- job:
	default:
	}
}

func inputWorker() {
	for args := range inputCh {
		runInput(args...)
	}
}

func swipeDuration(ms int) string {
	if ms <= 0 {
		ms = 160
	} else if ms < 80 {
		ms = 80
	} else if ms > 900 {
		ms = 900
	}
	return strconv.Itoa(ms)
}

// wakeInput turns the screen on. It is not the power toggle.
func wakeInput() []string {
	return []string{"keyevent", "224"}
}

// powerInput turns the screen off when it is on, and on when it is off.
// Key 26 is the hardware power key and can cut the set completely, so the
// page uses sleep and wake. The page stays up either way.
func powerInput() []string {
	return powerKey(screenIsOn(readPowerDump()))
}

func powerKey(on bool) []string {
	if on {
		return []string{"keyevent", "223"}
	}
	return wakeInput()
}

func readPowerDump() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/system/bin/dumpsys", "power").Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func screenIsOn(dump string) bool {
	for _, line := range strings.Split(dump, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "mWakefulness=") {
			continue
		}
		state := strings.TrimPrefix(line, "mWakefulness=")
		return state == "Awake" || state == "Dreaming"
	}
	return false
}

func allowedKey(code int) bool {
	switch code {
	case 3, 4, 19, 20, 21, 22, 23, 24, 25, 61, 66, 67:
		return true
	default:
		return false
	}
}

// encodeInputText prepares text for `input text`. Android replaces "%s" with a
// space and leaves every other "%" in the string, so a "%" that would be
// followed by "s" is sent on its own. Characters the virtual keyboard cannot
// produce are also split out so they do not drop the rest of the string.
func encodeInputText(s string) []string {
	kept := make([]rune, 0, 48)
	for _, r := range s {
		if len(kept) >= 48 {
			break
		}
		if allowedTextRune(r) {
			kept = append(kept, r)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	var parts []string
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		parts = append(parts, b.String())
		b.Reset()
	}
	for i, r := range kept {
		if !virtualKeyRune(r) {
			flush()
			parts = append(parts, string(r))
			continue
		}
		switch r {
		case ' ':
			b.WriteString("%s")
		case '%':
			b.WriteByte('%')
			if i+1 < len(kept) && kept[i+1] == 's' {
				flush()
			}
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return parts
}

func allowedTextRune(r rune) bool {
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	switch r {
	case ' ', '.', ',', '!', '?', '\'', '"', '-', '_', ':', ';', '(', ')', '/', '@', '+', '=', '&', '#', '*', '~', '%':
		return true
	default:
		return false
	}
}

func virtualKeyRune(r rune) bool {
	if r <= 0x7e {
		return true
	}
	return r == 'ç' || r == 'Ç'
}

func screenPoint(x, y float64) (int, int, bool) {
	if x < 0 || y < 0 || x > 1 || y > 1 {
		return 0, 0, false
	}
	w, h := screenSize()
	if w < 2 || h < 2 {
		return 0, 0, false
	}
	return int(x * float64(w-1)), int(y * float64(h-1)), true
}

func screenSize() (int, int) {
	screenMu.Lock()
	defer screenMu.Unlock()
	if screenW > 0 && time.Since(screenAt) < 30*time.Second {
		return screenW, screenH
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/system/bin/wm", "size").Output()
	if err != nil {
		if screenW > 0 {
			return screenW, screenH
		}
		return 1920, 1080
	}
	w, h := parseWM(string(out))
	screenW, screenH, screenAt = w, h, time.Now()
	return w, h
}

func parseWM(out string) (int, int) {
	var ow, oh, pw, ph int
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Override size:") {
			_, _ = fmt.Sscanf(line, "Override size: %dx%d", &ow, &oh)
		}
		if strings.HasPrefix(line, "Physical size:") {
			_, _ = fmt.Sscanf(line, "Physical size: %dx%d", &pw, &ph)
		}
	}
	if ow > 0 && oh > 0 {
		return ow, oh
	}
	if pw > 0 && ph > 0 {
		return pw, ph
	}
	return 1920, 1080
}

func runInput(args ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "/system/bin/input", args...).Run(); err != nil {
		log.Printf("input %s hatasi", args[0])
	}
}
