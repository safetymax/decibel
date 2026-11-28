// Command testrelay exposes the voice relay over plain HTTP for native client tests
// (no chat connection, no auth). Loopback only. Not part of the server.
//
//	POST /join?token=T&ch=1   -> offer SDP
//	POST /answer?token=T      body: answer SDP
//	GET  /offer?token=T       -> next renegotiation offer (204 if none)
//	POST /screen/start?token=T&q=720p30[&audio=1] -> upload offer SDP (audio: with a sound slot)
//	POST /screen/answer?token=T&kind=pub|sub   body: answer SDP
//	POST /screen/watch?token=T&sharer=S[&audio=1]
//	GET  /screen/offer?token=T                 -> next watch offer (204 if none)
//	POST /screen/stop?token=T
//	GET  /screen/closed?token=T                -> how often the watch connection was closed
package main

import (
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"

	"decibel/internal/voice"
)

type sink struct {
	mu      sync.Mutex
	offers  []string
	soffers []string
	closed  int
}

func (s *sink) Send(t string, d any) {
	switch t {
	case "voice.offer":
		s.mu.Lock()
		s.offers = append(s.offers, d.(map[string]any)["sdp"].(string))
		s.mu.Unlock()
	case "voice.screen.closed":
		s.mu.Lock()
		s.closed++
		s.mu.Unlock()
	case "voice.screen.offer":
		s.mu.Lock()
		s.soffers = append(s.soffers, d.(map[string]any)["sdp"].(string))
		s.mu.Unlock()
	}
}

func main() {
	addr := flag.String("listen", "127.0.0.1:7801", "HTTP address (UDP for voice on the same port)")
	flag.Parse()
	host, portS, _ := net.SplitHostPort(*addr)
	port, _ := strconv.Atoi(portS)
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(host), Port: port})
	if err != nil {
		log.Fatal(err)
	}
	sfu, err := voice.New(voice.Options{UDPConn: conn, Loopback: true})
	if err != nil {
		log.Fatal(err)
	}
	var mu sync.Mutex
	sinks := map[string]*sink{}
	get := func(tok string) *sink {
		mu.Lock()
		defer mu.Unlock()
		if sinks[tok] == nil {
			sinks[tok] = &sink{}
		}
		return sinks[tok]
	}
	http.HandleFunc("/join", func(w http.ResponseWriter, r *http.Request) {
		tok := r.URL.Query().Get("token")
		ch, _ := strconv.ParseInt(r.URL.Query().Get("ch"), 10, 64)
		offer, err := sfu.Join(ch, tok, get(tok), false, false)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		io.WriteString(w, offer)
	})
	http.HandleFunc("/answer", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if err := sfu.Answer(r.URL.Query().Get("token"), string(b)); err != nil {
			http.Error(w, err.Error(), 400)
		}
	})
	http.HandleFunc("/offer", func(w http.ResponseWriter, r *http.Request) {
		s := get(r.URL.Query().Get("token"))
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.offers) == 0 {
			w.WriteHeader(204)
			return
		}
		io.WriteString(w, s.offers[0])
		s.offers = s.offers[1:]
	})
	http.HandleFunc("/leave", func(w http.ResponseWriter, r *http.Request) {
		sfu.Leave(r.URL.Query().Get("token"), "left")
	})
	http.HandleFunc("/screen/start", func(w http.ResponseWriter, r *http.Request) {
		offer, err := sfu.ScreenStartWith(r.URL.Query().Get("token"), r.URL.Query().Get("q"), r.URL.Query().Get("audio") == "1")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		io.WriteString(w, offer)
	})
	http.HandleFunc("/screen/answer", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if err := sfu.ScreenAnswer(r.URL.Query().Get("token"), r.URL.Query().Get("kind"), string(b)); err != nil {
			http.Error(w, err.Error(), 400)
		}
	})
	http.HandleFunc("/screen/watch", func(w http.ResponseWriter, r *http.Request) {
		if err := sfu.ScreenWatchWith(r.URL.Query().Get("token"), r.URL.Query().Get("sharer"), r.URL.Query().Get("audio") == "1"); err != nil {
			http.Error(w, err.Error(), 400)
		}
	})
	http.HandleFunc("/screen/offer", func(w http.ResponseWriter, r *http.Request) {
		s := get(r.URL.Query().Get("token"))
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.soffers) == 0 {
			w.WriteHeader(204)
			return
		}
		io.WriteString(w, s.soffers[0])
		s.soffers = s.soffers[1:]
	})
	http.HandleFunc("/screen/stop", func(w http.ResponseWriter, r *http.Request) {
		sfu.ScreenStop(r.URL.Query().Get("token"))
	})
	http.HandleFunc("/screen/closed", func(w http.ResponseWriter, r *http.Request) {
		s := get(r.URL.Query().Get("token"))
		s.mu.Lock()
		defer s.mu.Unlock()
		io.WriteString(w, strconv.Itoa(s.closed))
	})
	log.Printf("test relay on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
