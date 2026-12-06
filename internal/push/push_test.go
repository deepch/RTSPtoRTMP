package push

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deepch/vdk/av"
	"github.com/deepch/vdk/av/relay"

	"github.com/deepch/RTSPtoRTMP/internal/fixture"
)

func stream(t *testing.T, ctx context.Context, c fixture.Clip) *relay.Stream {
	hub := relay.NewHub(ctx, relay.Options{
		Dial:       func(relay.Config) (relay.Source, error) { return fixture.NewSource(c), nil },
		RetryDelay: 20 * time.Millisecond,
		Logf:       t.Logf,
	})
	if err := hub.Add("cam", relay.Config{URL: "rtsp://cam/1"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hub.Wait)
	st, _ := hub.Get("cam")
	return st
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// receive runs ffmpeg as an RTMP server that saves what it gets and
// returns the URL and a function that waits for ffmpeg and probes the
// file: "codec,frames" per stream.
func receive(t *testing.T) (string, func() []string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	url := fmt.Sprintf("rtmp://127.0.0.1:%d/live/secret-key", freePort(t))
	out := filepath.Join(t.TempDir(), "out.flv")
	cmd := exec.Command("ffmpeg", "-v", "error", "-listen", "1", "-timeout", "20", "-analyzeduration", "500000", "-f", "flv", "-i", url, "-c", "copy", out)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() })
	time.Sleep(300 * time.Millisecond) // ffmpeg starts listening
	return url, func() []string {
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatalf("ffmpeg did not finish: %s", stderr.String())
		}
		probe, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-show_entries",
			"stream=codec_name,sample_rate,nb_read_frames", "-of", "csv=p=0", out).CombinedOutput()
		if err != nil {
			t.Fatalf("ffprobe: %v %s (server: %s)", err, probe, stderr.String())
		}
		// the silent audio must decode cleanly
		if dec, err := exec.Command("ffmpeg", "-v", "error", "-i", out, "-f", "null", "-").CombinedOutput(); err != nil || len(bytes.TrimSpace(dec)) > 0 {
			t.Errorf("decoding the received stream: %v %s", err, dec)
		}
		return strings.Fields(strings.TrimSpace(string(probe)))
	}
}

// publish runs a Pusher for d and returns its last status.
func publish(t *testing.T, c fixture.Clip, url, audio string, d time.Duration) Status {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// ffmpeg may still be starting: retry a refused dial quickly.
	p := New("cam", stream(t, ctx, c), url, Options{Audio: audio, Logf: t.Logf, RetryMin: 100 * time.Millisecond})
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	for deadline := time.Now().Add(10 * time.Second); p.Status().State != StateLive && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(d)
	st := p.Status()
	cancel()
	<-done
	return st
}

func TestPublish(t *testing.T) {
	h264 := fixture.Load(t, false)
	v265, p265 := fixture.Video(t, "test.h265", true)
	h265 := fixture.Clip{Codecs: []av.CodecData{v265}, Packets: p265}
	for _, tc := range []struct {
		name  string
		clip  fixture.Clip
		audio string
		want  []string // codec,sample rate prefixes
		desc  string
	}{
		{"camera AAC", h264, AudioAuto, []string{"h264,", "aac,48000,"}, "AAC 48 kHz"},
		{"H.265, silent", h265, AudioAuto, []string{"hevc,", "aac,44100,"}, "silent AAC"},
		{"forced silence", h264, AudioSilent, []string{"h264,", "aac,44100,"}, "silent AAC"},
		{"video only", h264, AudioNone, []string{"h264,"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url, wait := receive(t)
			st := publish(t, tc.clip, url, tc.audio, 3*time.Second)
			if st.State != StateLive || st.Audio != tc.desc || st.Bytes == 0 || st.Bitrate == 0 || st.Sessions != 1 {
				t.Errorf("status %+v", st)
			}
			got := wait()
			if len(got) != len(tc.want) {
				t.Fatalf("received %q, want %q", got, tc.want)
			}
			for i, w := range tc.want {
				if !strings.HasPrefix(got[i], w) {
					t.Errorf("stream %d: %q, want %s…", i, got[i], w)
				}
				// ~3 s of 25 fps video and 21.5 or 23.4 AAC frames/s
				var n int
				fmt.Sscanf(got[i][strings.LastIndex(got[i], ",")+1:], "%d", &n)
				if n < 40 {
					t.Errorf("stream %d: only %d frames", i, n)
				}
			}
		})
	}
}

type failingPublisher struct{}

func (failingPublisher) WriteHeader([]av.CodecData) error { return errors.New("publish denied") }
func (failingPublisher) WritePacket(av.Packet) error      { return nil }
func (failingPublisher) Close() error                     { return nil }
func (failingPublisher) TxBytes() uint64                  { return 0 }

func TestRetries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var dials atomic.Int32
	p := New("cam", stream(t, ctx, fixture.Load(t, false)), "rtmp://x/live/k", Options{
		RetryMin: 50 * time.Millisecond, RetryMax: 100 * time.Millisecond,
		Dial: func(context.Context, string) (Publisher, error) {
			if dials.Add(1)%2 == 1 {
				return nil, errors.New("dial tcp: connection refused")
			}
			return failingPublisher{}, nil
		},
	})
	go p.Run(ctx)
	deadline := time.Now().Add(5 * time.Second)
	for dials.Load() < 4 {
		if time.Now().After(deadline) {
			t.Fatalf("%d dials", dials.Load())
		}
		time.Sleep(20 * time.Millisecond)
	}
	st := p.Status()
	if st.State == StateLive || st.Error == "" || st.Sessions < 1 {
		t.Fatalf("status %+v", st)
	}
}

func TestNoVideo(t *testing.T) {
	a, ap := fixture.AAC(t)
	for i := range ap {
		ap[i].Idx = 0
	}
	if _, err := makePlan([]av.CodecData{a}, AudioAuto); !errors.Is(err, ErrNoVideo) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := New("cam", stream(t, ctx, fixture.Clip{Codecs: []av.CodecData{a}, Packets: ap}), "rtmp://x/live/k", Options{
		Dial: func(context.Context, string) (Publisher, error) {
			t.Error("dialed without video")
			return nil, errors.New("no")
		},
	})
	go p.Run(ctx)
	deadline := time.Now().Add(5 * time.Second)
	for p.Status().State != StateError {
		if time.Now().After(deadline) {
			t.Fatalf("status %+v", p.Status())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(p.Status().Error, "no H.264 or H.265") {
		t.Fatalf("status %+v", p.Status())
	}
}

func TestPlan(t *testing.T) {
	c := fixture.Load(t, false)
	for mode, want := range map[string]string{AudioAuto: "AAC 48 kHz", AudioCamera: "AAC 48 kHz", AudioSilent: "silent AAC", AudioNone: ""} {
		pl, err := makePlan(c.Codecs, mode)
		if err != nil || pl.audio != want || !strings.HasPrefix(pl.video, "H.264 ") {
			t.Errorf("%s: %+v %v", mode, pl, err)
		}
	}
	pl, _ := makePlan(c.Codecs[:1], AudioCamera)
	if len(pl.out) != 1 || pl.silent {
		t.Errorf("camera mode without audio: %+v", pl)
	}
}

func TestScrub(t *testing.T) {
	err := fmt.Errorf("publish rtmp://u:pw-1234@x/live/abcd-efgh rejected: %w", ErrCodecsChanged)
	got := scrub(err, "rtmp://u:pw-1234@x/live/abcd-efgh")
	if strings.Contains(got.Error(), "abcd-efgh") || strings.Contains(got.Error(), "pw-1234") || !errors.Is(got, ErrCodecsChanged) {
		t.Errorf("scrub: %v", got)
	}
	if e := errors.New("dial tcp: refused"); scrub(e, "rtmp://x/live/abcd-efgh") != e {
		t.Error("scrub changed a clean error")
	}
}
