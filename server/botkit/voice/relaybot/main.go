// Command relaybot plays a WebM/Opus file into the voice test relay (internal/voice/testrelay) with the
// bot voice code (botkit/voice), so native clients can be checked against bot audio without a server.
//
//	go run ./botkit/voice/relaybot -relay http://127.0.0.1:7801 -file botkit/voice/testdata/tone.webm
package main

import (
	"context"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	bv "decibel/botkit/voice"
)

type relay struct{ base, token string }

func (r relay) post(path, body string) (string, error) {
	res, err := http.Post(r.base+path, "text/plain", strings.NewReader(body))
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return string(b), err
}
func (r relay) Join(ctx context.Context, ch int64) (string, error) { return r.post("/join?token="+r.token+"&ch=1", "") }
func (r relay) Answer(ctx context.Context, sdp string) error {
	_, err := r.post("/answer?token="+r.token, sdp)
	return err
}
func (r relay) Leave(ctx context.Context) {}

func main() {
	base := flag.String("relay", "http://127.0.0.1:7801", "testrelay address")
	file := flag.String("file", "botkit/voice/testdata/tone.webm", "WebM/Opus to play")
	loops := flag.Int("loops", 5, "times to play the file")
	flag.Parse()
	r := relay{*base, "bot"}
	ctx := context.Background()
	v, err := bv.JoinWith(ctx, r, 1)
	if err != nil {
		log.Fatal(err)
	}
	go func() { // answer renegotiations (people joining)
		for {
			res, err := http.Get(*base + "/offer?token=bot")
			if err == nil {
				if res.StatusCode == 200 {
					b, _ := io.ReadAll(res.Body)
					v.Renegotiate(string(b))
				}
				res.Body.Close()
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	for i := 0; i < *loops; i++ {
		f, err := os.Open(*file)
		if err != nil {
			log.Fatal(err)
		}
		if err := v.Play(ctx, bv.NewWebM(f), nil); err != nil {
			log.Fatal(err)
		}
		f.Close()
	}
	log.Printf("sent %d packets", v.Sent.Load())
}
