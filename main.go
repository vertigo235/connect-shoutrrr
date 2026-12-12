// Command prusa-connect-shoutrrr reports printer events to shoutrrr targets.
// Standard library plus shoutrrr only: the wire protocol of docs/plugin-wire-protocol
// implemented by hand, no SDK import.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	name    = "prusa-connect-shoutrrr"
	release = "0.3.0"

	subWindow  = 1 << 16
	cursorFile = "cursor"
)

// displayList renders a list as the given label when it is empty, e.g. for
// logs where blank means "all".
func displayList(list []string, empty string) string {
	if len(list) == 0 {
		return empty
	}
	return fmt.Sprintf("%v", list)
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func logf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	fmt.Fprintf(os.Stderr, "%s: %s\n", name, msg)
	dbg.write(msg)
}

// flexBool and flexMap accept the values the host delivers: as JSON values
// or as text.
type flexBool bool

func (b *flexBool) UnmarshalJSON(p []byte) error {
	var v any
	if err := json.Unmarshal(p, &v); err != nil {
		return err
	}
	switch x := v.(type) {
	case bool:
		*b = flexBool(x)
	case string:
		*b = flexBool(x == "true")
	default:
		return fmt.Errorf("not a bool")
	}
	return nil
}

type flexMap map[string]string

func (m *flexMap) UnmarshalJSON(p []byte) error {
	var s string
	if json.Unmarshal(p, &s) == nil {
		if s == "" {
			*m = flexMap{}
			return nil
		}
		p = []byte(s)
	}
	var mm map[string]string
	if err := json.Unmarshal(p, &mm); err != nil {
		return err
	}
	*m = mm
	return nil
}

type flexList []string

func (l *flexList) UnmarshalJSON(p []byte) error {
	var s string
	if json.Unmarshal(p, &s) == nil {
		if s == "" {
			*l = nil
			return nil
		}
		p = []byte(s)
	}
	var ll []string
	if err := json.Unmarshal(p, &ll); err != nil {
		return err
	}
	*l = ll
	return nil
}

type settings struct {
	URLs        string   `json:"urls"` // one shoutrrr URL per line
	DeviceNames flexMap  `json:"device_names"`
	DryRun      flexBool `json:"dry_run"`
	Debug       flexBool `json:"debug"`
	Events      flexList `json:"events"`
	Outcomes    flexList `json:"job_outcomes"`

	// Visible host declarations keep self-hosted URLs inside the manifest's
	// egress boundary. The corresponding hosts remain in the secret URLs.
	BarkHost          string `json:"bark_host"`
	GotifyHost        string `json:"gotify_host"`
	GenericHost       string `json:"generic_host"`
	GoogleChatHost    string `json:"googlechat_host"`
	HomeAssistantHost string `json:"homeassistant_host"`
	LarkHost          string `json:"lark_host"`
	MatrixHost        string `json:"matrix_host"`
	MattermostHost    string `json:"mattermost_host"`
	MQTTHost          string `json:"mqtt_host"`
	NtfyHost          string `json:"ntfy_host"`
	OpsgenieHost      string `json:"opsgenie_host"`
	PagerDutyHost     string `json:"pagerduty_host"`
	RocketChatHost    string `json:"rocketchat_host"`
	SignalHost        string `json:"signal_host"`
	SMTPHost          string `json:"smtp_host"`
	SMTPTokenHost     string `json:"smtp_token_host"`
	TeamsHost         string `json:"teams_host"`
	TelegramAPIHost   string `json:"telegram_api_host"`
	XMPPHost          string `json:"xmpp_host"`
	ZulipHost         string `json:"zulip_host"`
	// TestMessage, when not empty, makes the module send one test message on
	// the configure that sets it. Clear the field to stop future test sends.
	TestMessage string `json:"test_message"`
}

// urls splits the urls option into its individual URLs, dropping empty lines.
func (s *settings) urls() []string {
	if s.URLs == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(s.URLs, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// lang is fixed to English.
func (s *settings) lang() string { return normLang("") }

type app struct {
	ch       *channel
	nextSID  atomic.Uint32
	subs     sync.Map // sid -> *subStream
	lines    chan []byte
	issueSig map[string]string
	calls    sync.Map // sid -> chan frame
	resub    chan struct{}
	started  atomic.Bool
	cfg      atomic.Pointer[settings]
	dataDir  atomic.Pointer[string]
	types    atomic.Pointer[[]string]
	sender   atomic.Pointer[shoutrrrSender]
	out      chan note
	seen     []string
}

func (a *app) answer(sid uint32, id json.RawMessage, result any, e *rpcErr) {
	m := rpcMsg{JSONRPC: "2.0", ID: id}
	if e != nil {
		m.Error = e
	} else {
		b, _ := json.Marshal(result)
		m.Result = b
	}
	b, _ := json.Marshal(m)
	if err := a.ch.write(sid, kindControl, b); err != nil {
		logf("answer: %v", err)
		return
	}
	_ = a.ch.write(sid, kindEnd, nil)
}

// call invokes a host method, e.g. device.get.
func (a *app) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	sid := a.nextSID.Add(2)
	ch := make(chan frame, 4)
	a.calls.Store(sid, ch)
	defer a.calls.Delete(sid)
	p, _ := json.Marshal(params)
	req, _ := json.Marshal(rpcMsg{JSONRPC: "2.0", Method: method, Params: p, ID: json.RawMessage(`1`)})
	if err := a.ch.write(sid, kindControl, req); err != nil {
		return nil, err
	}
	_ = a.ch.write(sid, kindEnd, nil)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		select {
		case f := <-ch:
			switch f.kind {
			case kindControl:
				var m rpcMsg
				if err := json.Unmarshal(f.payload, &m); err != nil {
					return nil, err
				}
				if m.Error != nil {
					return nil, m.Error
				}
				return m.Result, nil
			case kindReset:
				return nil, errors.New("stream reset")
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// resolveName asks the server for the printer's name: first a name the
// operator gave it, then the hostname the printer itself reports, last the
// setting device_names.
func (a *app) resolveName(ctx context.Context, id string, fallback map[string]string, lang string) string {
	res, err := a.call(ctx, "device.get", map[string]string{"id": id})
	if err == nil {
		var d struct {
			Name   string                     `json:"name"`
			Model  string                     `json:"model"`
			Serial string                     `json:"serial"`
			State  map[string]json.RawMessage `json:"state"`
		}
		if json.Unmarshal(res, &d) == nil {
			if d.Name != "" && d.Name != strings.TrimSpace(d.Model+" "+d.Serial) {
				return d.Name
			}
			var host string
			if json.Unmarshal(d.State["/network/hostname"], &host) == nil && host != "" {
				return host
			}
			if d.Name != "" {
				return d.Name
			}
		}
	} else {
		logf("device.get: %v", err)
	}
	return deviceName(fallback, id, lang)
}

func deviceName(names map[string]string, id, lang string) string {
	if n := names[id]; n != "" {
		return n
	}
	return tr(lang, "printer")
}

// The cursor lives in the data directory the host grants the module (needs: data).
func (a *app) cursorFile() string {
	dir := a.dataDir.Load()
	if dir == nil || *dir == "" {
		return ""
	}
	return filepath.Join(*dir, cursorFile)
}

func (a *app) loadCursor() string {
	f := a.cursorFile()
	if f == "" {
		return ""
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (a *app) saveCursor(c string) {
	f := a.cursorFile()
	if f == "" || c == "" {
		return
	}
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, []byte(c), 0o600); err != nil {
		logf("cursor not saved: %v", err)
		return
	}
	if err := os.Rename(tmp, f); err != nil {
		logf("cursor not saved: %v", err)
	}
}

func (a *app) handle(ctx context.Context, f frame, stop func()) {
	var m rpcMsg
	if err := json.Unmarshal(f.payload, &m); err != nil || m.Method == "" {
		logf("stream %d: control frame is not a request", f.sid)
		return
	}
	switch m.Method {
	case "plugin.info":
		a.answer(f.sid, m.ID, map[string]any{
			"name": name, "version": release, "contract": "1.0.0",
			"serves": []string{"plugin.configure"},
		}, nil)
	case "plugin.configure":
		var p struct {
			Config json.RawMessage `json:"config"`
			Grants *struct {
				Data string `json:"data"`
			} `json:"grants"`
		}
		_ = json.Unmarshal(m.Params, &p)
		var s settings
		dec := json.NewDecoder(bytes.NewReader(p.Config))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&s); err != nil {
			a.answer(f.sid, m.ID, nil, &rpcErr{Code: -32602, Message: "settings not readable: " + err.Error()})
			return
		}
		urls := s.urls()
		if !bool(s.DryRun) && len(urls) == 0 {
			a.answer(f.sid, m.ID, nil, &rpcErr{Code: -32602, Message: "urls are required unless dry_run is on"})
			return
		}
		var types []string
		for _, k := range s.Events {
			sp := specByKey(k)
			if sp == nil {
				a.answer(f.sid, m.ID, nil, &rpcErr{Code: -32602, Message: "unknown event " + k})
				return
			}
			types = append(types, sp.typ)
		}
		for _, o := range s.Outcomes {
			if o != "finished" && o != "failed" && o != "cancelled" && o != "unknown" {
				a.answer(f.sid, m.ID, nil, &rpcErr{Code: -32602, Message: "unknown job outcome " + o})
				return
			}
		}
		var configuredSender *shoutrrrSender
		if len(urls) > 0 {
			var err error
			configuredSender, err = newShoutrrrSender(urls, &s)
			if err != nil {
				// Do not log the error: a Shoutrrr parser may echo a secret URL.
				logf("sender rejected configured URLs")
				a.answer(f.sid, m.ID, nil, &rpcErr{Code: -32602, Message: "urls not readable"})
				return
			}
		}

		old := a.types.Load()
		alreadyRunning := a.started.Load()
		var oldTypes []string
		if old != nil {
			oldTypes = *old
		}
		a.types.Store(&types)
		a.cfg.Store(&s)
		dir := ""
		if p.Grants != nil {
			dir = p.Grants.Data
		}
		a.dataDir.Store(&dir)
		if dir == "" {
			logf("no data directory: the cursor is not kept, events in the gap are lost across a restart")
		}
		dbg.set(dir, bool(s.Debug))
		dlog("debug log on, version %s, file %s (credentials are never written)", release, dbg.path)

		oldSender := a.sender.Swap(nil)
		if !bool(s.DryRun) {
			a.sender.Store(configuredSender)
		} else {
			configuredSender.close()
		}
		if oldSender != nil {
			oldSender.close()
		}
		var names []string
		for k := range s.DeviceNames {
			names = append(names, k)
		}
		sort.Strings(names)
		logf("configure: dry_run=%v, urls=%d, devices=%d, events=%s, outcomes=%s, debug=%v", bool(s.DryRun), len(urls), len(names), displayList(s.Events, "(all)"), displayList(s.Outcomes, "(all)"), bool(s.Debug))
		a.answer(f.sid, m.ID, nil, nil)
		if len(types) == 0 {
			logf("events is blank: subscribing to every event type the module may observe")
		}
		if a.started.CompareAndSwap(false, true) {
			go a.senderLoop(ctx)
			go a.worker(ctx)
			go a.subscribeLoop(ctx)
		}
		// A type change reaches the subscription without waiting for it to
		// end. Not on the first configure: the loop starts in the same
		// configure call and need not be woken.
		// A test message is a one-shot: set the field once, save, see it go,
		// then clear it. It travels the same queue and sender as an event
		// message, so it is sent in the same order, and dry_run logs what it
		// would send.
		if s.TestMessage != "" {
			cfgCopy := s
			go a.testMessage(cfgCopy, ctx)
		}
		if alreadyRunning && !sameStrings(oldTypes, types) {
			a.signalResub()
		}
	case "plugin.shutdown":
		logf("shutdown")
		a.answer(f.sid, m.ID, nil, nil)
		if sender := a.sender.Swap(nil); sender != nil {
			sender.close()
		}
		go func() { time.Sleep(200 * time.Millisecond); stop() }()
	default:
		a.answer(f.sid, m.ID, nil, &rpcErr{Code: -32601, Message: "method not found"})
	}
}

func (a *app) subscribeLoop(ctx context.Context) {
	for ctx.Err() == nil {
		cursor := a.loadCursor()
		sid := a.nextSID.Add(2)
		a.subs.Store(sid, &subStream{})
		params := map[string]any{"interval_ms": 1000}
		if cursor != "" {
			params["resume"] = cursor
		}
		loadedTypes := a.types.Load()
		params["types"] = loadedTypes
		p, _ := json.Marshal(params)
		req, _ := json.Marshal(rpcMsg{JSONRPC: "2.0", Method: "bus.subscribe", Params: p, ID: json.RawMessage(`1`)})
		if err := a.ch.credit(sid, subWindow); err != nil {
			logf("subscribe credit: %v", err)
			return
		}
		if err := a.ch.write(sid, kindControl, req); err != nil {
			logf("subscribe: %v", err)
			return
		}
		logf("subscribe: stream %d open, resumed=%v", sid, cursor != "")
		select {
		case <-a.resub:
		case <-ctx.Done():
			return
		}
		a.subs.Delete(sid)
		select {
		case <-time.After(5 * time.Second):
		case <-ctx.Done():
			return
		}
	}
}

func (a *app) signalResub() {
	select {
	case a.resub <- struct{}{}:
	default:
	}
}

// onSub consumes a frame on a stream this module opened.
func (a *app) onSub(ctx context.Context, sid uint32, st *subStream, f frame) {
	switch f.kind {
	case kindControl:
		var m rpcMsg
		if json.Unmarshal(f.payload, &m) == nil && m.Error != nil {
			logf("subscribe refused: %v", m.Error)
			a.signalResub()
		}
	case kindData:
		if len(f.payload) > 0 {
			_ = a.ch.credit(sid, uint32(len(f.payload)))
		}
		st.mu.Lock()
		st.buf.Write(f.payload)
		var lines [][]byte
		for {
			i := bytes.IndexByte(st.buf.Bytes(), '\n')
			if i < 0 {
				break
			}
			line := append([]byte(nil), st.buf.Next(i + 1)[:i]...)
			lines = append(lines, line)
		}
		st.mu.Unlock()
		// Never work in the read loop: window calls the host, whose answer is read by this loop.
		for _, l := range lines {
			select {
			case a.lines <- l:
			default:
				logf("window queue full, a window dropped")
			}
		}
	case kindEnd:
		logf("subscribe: host ended stream %d", sid)
		a.signalResub()
	case kindReset:
		logf("subscribe: stream %d reset: %s", sid, string(f.payload))
		a.signalResub()
	}
}

func (a *app) window(ctx context.Context, line []byte) {
	var w struct {
		Events []json.RawMessage `json:"events"`
		Cursor string            `json:"cursor"`
		Resync bool              `json:"resync"`
	}
	if err := json.Unmarshal(line, &w); err != nil {
		logf("window not readable: %v", err)
		return
	}
	if w.Resync {
		logf("resync: continuity lost, events may be missing")
	}
	cfg := a.cfg.Load()
	dropped := false
	for _, raw := range w.Events {
		var env struct {
			ID      string          `json:"id"`
			Type    string          `json:"type"`
			Subject string          `json:"subject"`
			Data    json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			continue
		}
		if a.duplicate(env.ID) {
			continue
		}
		loadedTypes := a.types.Load()
		sp := specByType(env.Type)
		if sp == nil || (loadedTypes != nil && len(*loadedTypes) > 0 && !contains(*loadedTypes, env.Type)) {
			continue
		}
		if sp.raw || sp.job {
			logf("raw %s id=%s: %s", env.Type, env.ID, string(env.Data))
		}
		if sp.job {
			// The host re-announces the ending of one job (observed after a filament change).
			var j jobData
			if json.Unmarshal(env.Data, &j) == nil && (j.JobID != "" || j.Started != "") {
				if a.duplicate(env.Type + "|" + env.Subject + "|" + j.JobID + "|" + j.Started + "|" + j.Outcome) {
					logf("job event already reported, skipped: %s job=%s", env.Type, j.JobID)
					continue
				}
			}
		}
		dev := ""
		if sp.device {
			dev = a.resolveName(ctx, strings.TrimPrefix(env.Subject, "device:"), cfg.DeviceNames, cfg.lang())
		}
		n, ok := sp.build(env.Data, dev, cfg, a)
		if !ok {
			continue
		}
		select {
		case a.out <- n:
		default:
			dropped = true
			logf("queue full, message dropped: %s", n.title)
		}
	}
	// The cursor is the only thing that keeps a window from being repeated
	// after a restart, so it moves only when nothing was lost: a dropped
	// message is then rebuilt from this window on the next start.
	if !dropped {
		a.saveCursor(w.Cursor)
	}
}

func (a *app) duplicate(id string) bool {
	for _, s := range a.seen {
		if s == id {
			return true
		}
	}
	a.seen = append(a.seen, id)
	if len(a.seen) > 512 {
		a.seen = a.seen[len(a.seen)-512:]
	}
	return false
}

// worker processes the windows one at a time, off the read loop.
func (a *app) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case l := <-a.lines:
			a.window(ctx, l)
		}
	}
}

// senderLoop reads the queue so the bus never waits on a send.
func (a *app) senderLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case n := <-a.out:
			cfg := a.cfg.Load()
			if bool(cfg.DryRun) {
				logf("dry_run, would send: %q | %q", n.title, n.body)
				continue
			}
			sender := a.sender.Load()
			if sender == nil {
				logf("no sender configured, message dropped: %q", n.title)
				continue
			}
			var err error
			for i, wait := range []time.Duration{0, 2 * time.Second, 5 * time.Second} {
				if wait > 0 {
					timer := time.NewTimer(wait)
					select {
					case <-ctx.Done():
						return
					case <-timer.C:
					}
					timer.Stop()
				}
				t0 := time.Now()
				sendCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
				err = sender.send(sendCtx, n)
				cancel()
				dlog("send attempt %d: %v after %s", i+1, err, time.Since(t0).Round(time.Millisecond))
				if err == nil {
					break
				}
				logf("send attempt %d: %v", i+1, err)
			}
			if err != nil {
				logf("message dropped: %q", n.title)
			} else {
				logf("sent: %q", n.title)
			}
		}
	}
}

type subStream struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func testMessageBody(text string, now time.Time) string {
	return fmt.Sprintf("%s\n\nSent at %s", strings.TrimSpace(text), now.Local().Format("2006-01-02 15:04:05"))
}

// testMessage sends the message the operator asked for, and logs the result.
// The text is operator-supplied and this is the only place it appears, so
// it is never written to the debug log or the cursor file.
func (a *app) testMessage(s settings, ctx context.Context) {
	test := note{
		title: "Test notification",
		body:  testMessageBody(s.TestMessage, time.Now()),
		kind:  "info",
	}
	if bool(s.DryRun) {
		logf("test_message dry_run, would send: %q", test.body)
		return
	}
	sender := a.sender.Load()
	if sender == nil {
		logf("test_message: no sender configured (dry_run is off?)")
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	if err := sender.send(sendCtx, test); err != nil {
		logf("test_message: send failed: %v", err)
	} else {
		logf("test_message: sent")
	}
	cancel()
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := &app{
		ch:       &channel{r: bufio.NewReaderSize(os.Stdin, 64<<10), w: os.Stdout},
		resub:    make(chan struct{}, 1),
		out:      make(chan note, 64),
		issueSig: map[string]string{},
		lines:    make(chan []byte, 256),
	}
	if _, err := os.Stdout.WriteString(`{"protocol":1,"min_minor":0,"max_minor":0,"address":"stdio"}` + "\n"); err != nil {
		return err
	}
	logf("started %s", release)
	for {
		f, err := a.ch.read()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if v, ok := a.subs.Load(f.sid); ok {
			a.onSub(ctx, f.sid, v.(*subStream), f)
			continue
		}
		if v, ok := a.calls.Load(f.sid); ok {
			select {
			case v.(chan frame) <- f:
			default:
			}
			continue
		}
		switch f.kind {
		case kindControl:
			go a.handle(ctx, f, stop)
		case kindEnd, kindCredit:
			// End-of-stream and credit frames addressed to us: neither is
			// ours to answer, so they are not worth a log line.
		default:
			logf("frame kind %d for sid %d: ignored", f.kind, f.sid)
		}
		if ctx.Err() != nil {
			return nil
		}
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}
