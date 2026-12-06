// Package server is the status page and API: which camera is pushed
// where, and how it is going.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/deepch/vdk/av"
	"github.com/deepch/vdk/av/relay"

	"github.com/deepch/RTSPtoRTMP/internal/config"
	"github.com/deepch/RTSPtoRTMP/internal/push"
)

// Stream is a camera and its pushers.
type Stream struct {
	Name    string
	URL     string // the camera URL, redacted before it is shown
	Audio   string
	Relay   *relay.Stream
	Targets []Target
}

// Target is one RTMP destination of a stream.
type Target struct {
	URL    string // redacted before it is shown
	Pusher *push.Pusher
}

// Options configure the server.
type Options struct {
	// CORSOrigins are the allowed origins. Empty allows any origin.
	CORSOrigins []string
	// Web holds templates/ and static/. Nil serves the API only.
	Web fs.FS
}

// Server serves HTTP. Create it with New.
type Server struct {
	streams []Stream
	opts    Options
	tmpl    *template.Template
	mux     *http.ServeMux
	started time.Time
}

// New builds the handler.
func New(streams []Stream, opts Options) (*Server, error) {
	sort.Slice(streams, func(i, j int) bool { return streams[i].Name < streams[j].Name })
	s := &Server{streams: streams, opts: opts, mux: http.NewServeMux(), started: time.Now()}
	s.mux.HandleFunc("GET /api/streams", s.list)
	if opts.Web != nil {
		tmpl, err := template.ParseFS(opts.Web, "templates/*.tmpl")
		if err != nil {
			return nil, err
		}
		static, err := fs.Sub(opts.Web, "static")
		if err != nil {
			return nil, err
		}
		s.tmpl = tmpl
		s.mux.HandleFunc("GET /{$}", s.index)
		s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	}
	return s, nil
}

// ServeHTTP applies CORS and routes the request.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	if origin := r.Header.Get("Origin"); len(s.opts.CORSOrigins) == 0 {
		h.Set("Access-Control-Allow-Origin", "*")
	} else if origin != "" && (slices.Contains(s.opts.CORSOrigins, origin) || slices.Contains(s.opts.CORSOrigins, "*")) {
		h.Set("Access-Control-Allow-Origin", origin)
		h.Add("Vary", "Origin")
	}
	if r.Method == http.MethodOptions {
		h.Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := s.tmpl.ExecuteTemplate(w, "index.tmpl", map[string]any{"Streams": s.status()}); err != nil {
		log.Printf("http: render: %v", err)
	}
}

// StreamStatus is an element of GET /api/streams.
type StreamStatus struct {
	Name    string         `json:"name"`
	Source  string         `json:"source"`
	Camera  string         `json:"camera"` // "connected" or "connecting"
	Tracks  []string       `json:"tracks"` // e.g. "H.264 1920×1080", "AAC 48 kHz"
	Audio   string         `json:"audio"`  // the audio mode
	Targets []TargetStatus `json:"targets"`
}

// TargetStatus is the state of one RTMP destination.
type TargetStatus struct {
	URL string `json:"url"`
	push.Status
	// Uptime is the seconds the target has been live, 0 when it is not.
	Uptime int64 `json:"uptime"`
}

func (s *Server) status() []StreamStatus {
	out := make([]StreamStatus, 0, len(s.streams))
	for _, st := range s.streams {
		ss := StreamStatus{Name: st.Name, Source: config.Redact(st.URL), Audio: st.Audio, Camera: "connecting", Tracks: []string{}, Targets: []TargetStatus{}}
		// A cancelled context: the codecs if they are ready, no waiting.
		if codecs, err := st.Relay.Codecs(done); err == nil {
			ss.Camera = "connected"
			for _, c := range codecs {
				if c != nil {
					ss.Tracks = append(ss.Tracks, describe(c))
				}
			}
		}
		for _, t := range st.Targets {
			ts := TargetStatus{URL: config.Redact(t.URL), Status: t.Pusher.Status()}
			if ts.State == push.StateLive {
				ts.Uptime = int64(time.Since(ts.Since).Seconds())
			}
			ss.Targets = append(ss.Targets, ts)
		}
		out = append(out, ss)
	}
	return out
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(s.status())
}

var done = func() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}()

func describe(c av.CodecData) string {
	switch c.Type() {
	case av.H264, av.H265:
		name := map[av.CodecType]string{av.H264: "H.264", av.H265: "H.265"}[c.Type()]
		if v, ok := c.(av.VideoCodecData); ok && v.Width() > 0 {
			return fmt.Sprintf("%s %d×%d", name, v.Width(), v.Height())
		}
		return name
	case av.AAC:
		return fmt.Sprintf("AAC %g kHz", float64(c.(av.AudioCodecData).SampleRate())/1000)
	case av.PCM_ALAW, av.PCM_MULAW:
		return "G.711"
	case av.OPUS:
		return "Opus"
	}
	return c.Type().String()
}
