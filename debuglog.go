package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	debugFile = "debug.log"
	debugMax  = 2 << 20 // 2 MB; past that it rotates (one previous file stays)
)

// debugLog writes everything relevant to a file in the data directory on
// request. Off: nothing is written and existing files are removed.
// Credentials never belong in this file; callers must not pass it any.
type debugLog struct {
	mu   sync.Mutex
	path string
	on   bool
}

var dbg debugLog

func (d *debugLog) set(dir string, on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if dir == "" {
		// No directory granted: nothing to write, and any file this
		// session left behind from a previous configure is removed.
		if d.path != "" {
			_ = os.Remove(d.path)
			_ = os.Remove(d.path + ".1")
			d.path = ""
		}
		d.on = false
		return
	}
	d.path = filepath.Join(dir, debugFile)
	if !on {
		_ = os.Remove(d.path)
		_ = os.Remove(d.path + ".1")
	}
	d.on = on
}

func (d *debugLog) write(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.on {
		return
	}
	if st, err := os.Stat(d.path); err == nil && st.Size() > debugMax {
		_ = os.Rename(d.path, d.path+".1")
	}
	f, err := os.OpenFile(d.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02T15:04:05.000-07:00"), line)
}

// dlog writes only to the debug file, not to the host log.
func dlog(format string, a ...any) { dbg.write(fmt.Sprintf(format, a...)) }
