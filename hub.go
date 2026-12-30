package main

// Letting other programs watch her.
//
// The tick stream still goes to stdout, so `| tee`, `| grep` and a pipe into
// anything keep working. With -listen it also goes to a Unix socket, which
// buys three things a pipe cannot:
//
//   - A renderer can come and go. Press escape in flyeye forty times an hour
//     and she never notices; down a pipe, her stdout closes and she dies.
//   - A new client is told where she is immediately, instead of staring at an
//     empty screen until she happens to move.
//   - Several things can watch at once: a renderer, a plotter, a synth.
//
// A client that stops reading is dropped, never waited for. Nothing watching
// her is allowed to stall her.

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
)

const clientBacklog = 4096 // lines held for a slow client before it is dropped

type hub struct {
	mu      sync.Mutex
	clients map[chan string]bool

	// what a client needs to make sense of the stream from the middle of it
	preface []string // R and K: the root and the channel order, sent once
	place   []string // the current P and its C lines
}

func listen(path string) (*hub, error) {
	os.Remove(path) // a socket left behind by a previous run
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	h := &hub{clients: map[chan string]bool{}}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go h.serve(c)
		}
	}()
	return h, nil
}

// serve hands one client the catch-up lines and then the live stream.
func (h *hub) serve(c net.Conn) {
	ch := make(chan string, clientBacklog)

	h.mu.Lock()
	catchUp := append(append([]string(nil), h.preface...), h.place...)
	h.clients[ch] = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.clients, ch)
		h.mu.Unlock()
		c.Close()
	}()

	w := bufio.NewWriter(c)
	for _, l := range catchUp {
		if _, err := w.WriteString(l); err != nil {
			return
		}
	}
	if err := w.Flush(); err != nil {
		return
	}
	for l := range ch {
		if _, err := w.WriteString(l); err != nil {
			return
		}
		// flush at the end of each window, so a renderer sees a whole tick at
		// once rather than a line at a time
		if strings.HasPrefix(l, "T ") || len(ch) == 0 {
			if err := w.Flush(); err != nil {
				return
			}
		}
	}
}

// publish sends a line to everyone watching, and remembers the ones a late
// arrival will need. Each line already ends in a newline.
func (h *hub) publish(line string) {
	h.mu.Lock()
	switch {
	case strings.HasPrefix(line, "R "), strings.HasPrefix(line, "K "):
		h.preface = append(h.preface, line)
	case strings.HasPrefix(line, "P "):
		h.place = []string{line}
	case strings.HasPrefix(line, "C "):
		h.place = append(h.place, line)
	}
	for ch := range h.clients {
		select {
		case ch <- line:
		default: // not keeping up, so let it go
			delete(h.clients, ch)
			close(ch)
		}
	}
	h.mu.Unlock()
}

// emit is the one place her life is written down: to stdout always, and to
// anything watching the socket.
func (f *fly) emit(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	os.Stdout.WriteString(s)
	if f.hub != nil {
		f.hub.publish(s)
	}
}
