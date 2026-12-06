package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/deepch/vdk/av"
	"github.com/deepch/vdk/av/relay"

	"github.com/deepch/RTSPtoRTMP/internal/fixture"
	"github.com/deepch/RTSPtoRTMP/internal/push"
)

const (
	camURL  = "rtsp://admin:hunter2@10.0.0.7/stream1"
	liveURL = "rtmp://a.rtmp.youtube.com/live2/abcd-efgh-ijkl-mnop"
	deadURL = "rtmp://127.0.0.1:1/live/secret-key"
)

// sink accepts everything.
type sink struct{ n uint64 }

func (s *sink) WriteHeader([]av.CodecData) error { return nil }
func (s *sink) WritePacket(p av.Packet) error    { s.n += uint64(len(p.Data)); return nil }
func (s *sink) Close() error                     { return nil }
func (s *sink) TxBytes() uint64                  { return s.n }

// setup runs one camera pushed to a working and a refusing server.
func setup(t *testing.T, web bool) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	hub := relay.NewHub(ctx, relay.Options{
		Dial: func(relay.Config) (relay.Source, error) { return fixture.NewSource(fixture.Load(t, false)), nil },
		Logf: t.Logf,
	})
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait(); hub.Wait() })
	if err := hub.Add("Lobby", relay.Config{URL: camURL}); err != nil {
		t.Fatal(err)
	}
	st, _ := hub.Get("Lobby")
	stream := Stream{Name: "Lobby", URL: camURL, Audio: "auto", Relay: st}
	for _, u := range []string{liveURL, deadURL} {
		p := push.New("Lobby", st, u, push.Options{
			Logf: t.Logf,
			Dial: func(context.Context, string) (push.Publisher, error) {
				if u == deadURL {
					return nil, errors.New("dial tcp 127.0.0.1:1: connect: connection refused")
				}
				return &sink{}, nil
			},
		})
		wg.Go(func() { p.Run(ctx) })
		stream.Targets = append(stream.Targets, Target{URL: u, Pusher: p})
	}
	opts := Options{CORSOrigins: []string{"https://ok.example"}}
	if web {
		opts.Web = os.DirFS("../../web")
	}
	s, err := New([]Stream{stream}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func get(t *testing.T, h http.Handler, path string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAPI(t *testing.T) {
	s := setup(t, false)
	var got []StreamStatus
	deadline := time.Now().Add(5 * time.Second)
	for {
		w := get(t, s, "/api/streams")
		if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%d %s", w.Code, w.Header())
		}
		got = nil
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got) == 1 && got[0].Camera == "connected" && got[0].Targets[0].State == push.StateLive &&
			got[0].Targets[0].Bytes > 0 && got[0].Targets[1].State == push.StateError {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not ready: %+v", got)
		}
		time.Sleep(50 * time.Millisecond)
	}
	g := got[0]
	if g.Name != "Lobby" || g.Source != "rtsp://admin:xxxxx@10.0.0.7/stream1" || g.Audio != "auto" {
		t.Errorf("stream %+v", g)
	}
	if strings.Join(g.Tracks, ", ") != "H.264 160×96, AAC 48 kHz" {
		t.Errorf("tracks %q", g.Tracks)
	}
	live, dead := g.Targets[0], g.Targets[1]
	if live.URL != "rtmp://a.rtmp.youtube.com/live2/••••mnop" || live.Video != "H.264 160×96" || live.Audio != "AAC 48 kHz" || live.Sessions != 1 {
		t.Errorf("live %+v", live)
	}
	if dead.URL != "rtmp://127.0.0.1:1/live/••••-key" || !strings.Contains(dead.Error, "connection refused") || dead.Uptime != 0 {
		t.Errorf("dead %+v", dead)
	}
}

func TestIndex(t *testing.T) {
	s := setup(t, true)
	w := get(t, s, "/")
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "Lobby") || !strings.Contains(body, "/static/js/app.js") {
		t.Fatalf("%d %s", w.Code, body)
	}
	for _, secret := range []string{"hunter2", "abcd-efgh", "secret-key"} {
		if strings.Contains(body, secret) {
			t.Errorf("page shows %q", secret)
		}
	}
	// The first render is the same JSON as the API, for the script.
	m := regexp.MustCompile(`(?s)<script id="initial" type="application/json">(.*?)</script>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no initial data")
	}
	var data []StreamStatus
	if err := json.Unmarshal([]byte(m[1]), &data); err != nil || len(data) != 1 || data[0].Name != "Lobby" {
		t.Errorf("initial data %v %q", err, m[1])
	}

	w = get(t, s, "/static/js/app.js")
	if b, _ := io.ReadAll(w.Body); w.Code != 200 || !strings.Contains(string(b), "/api/streams") {
		t.Errorf("app.js: %d", w.Code)
	}
	if w := get(t, s, "/nope"); w.Code != 404 {
		t.Errorf("/nope: %d", w.Code)
	}
}

func TestAPIOnly(t *testing.T) {
	s := setup(t, false)
	if w := get(t, s, "/"); w.Code != 404 {
		t.Errorf("/ without web: %d", w.Code)
	}
}

func TestCORS(t *testing.T) {
	s := setup(t, false)
	if w := get(t, s, "/api/streams", "Origin", "https://ok.example"); w.Header().Get("Access-Control-Allow-Origin") != "https://ok.example" {
		t.Errorf("allowed origin: %q", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w := get(t, s, "/api/streams", "Origin", "https://evil.example"); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("other origin allowed")
	}
	r := httptest.NewRequest("OPTIONS", "/api/streams", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Errorf("OPTIONS: %d", w.Code)
	}
}
