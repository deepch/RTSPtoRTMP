package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cfg, warnings, err := Parse([]byte(`{
	  "server": {"http_port": "8083", "cross_origin_domains": ["https://app.example"]},
	  "streams": {
	    "cam": {"url": "rtsps://user:pass@10.0.0.2/stream1", "audio": "silent",
	            "push": ["rtmp://a.rtmp.youtube.com/live2/abcd-efgh", "rtmps://live-api-s.facebook.com:443/rtmp/FB-1"],
	            "debug": true, "udp": true, "insecure_tls": true}
	  }
	}`))
	if err != nil || len(warnings) != 0 {
		t.Fatalf("Parse: %v %v", err, warnings)
	}
	if cfg.Server.HTTPPort != ":8083" {
		t.Errorf("bare port not normalized: %q", cfg.Server.HTTPPort)
	}
	if s := cfg.Server; s.CrossOriginDomains[0] != "https://app.example" {
		t.Errorf("server = %+v", cfg.Server)
	}
	if c := cfg.Streams["cam"]; c.Audio != AudioSilent || len(c.Push) != 2 || !c.Debug || !c.UDP || !c.InsecureTLS || c.URL == "" {
		t.Errorf("stream = %+v", c)
	}
}

func TestParseWarnsOnUnknownKeys(t *testing.T) {
	_, warnings, err := Parse([]byte(`{"streams": {"cam": {"url": "rtsp://x", "sound": true}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"sound"`) {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestParseErrors(t *testing.T) {
	for name, data := range map[string]string{
		"syntax":       `{"streams": }`,
		"no url":       `{"streams": {"cam": {}}}`,
		"empty name":   `{"streams": {" ": {"url": "rtsp://x"}}}`,
		"push scheme":  `{"streams": {"cam": {"url": "rtsp://x", "push": ["http://example.com/live"]}}}`,
		"push no host": `{"streams": {"cam": {"url": "rtsp://x", "push": ["rtmp:///live/key"]}}}`,
		"audio":        `{"streams": {"cam": {"url": "rtsp://x", "audio": "loud"}}}`,
	} {
		if _, _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestDefaults(t *testing.T) {
	cfg, _, err := Parse([]byte(`{"streams": {"cam": {"url": "rtsp://x"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.HTTPPort != DefaultAddr || cfg.Streams["cam"].Audio != AudioAuto {
		t.Fatalf("defaults = %+v", cfg)
	}
	for in, want := range map[string]string{"": ":8083", "9000": ":9000", ":9000": ":9000", "127.0.0.1:80": "127.0.0.1:80"} {
		if got := NormalizeAddr(in); got != want {
			t.Errorf("NormalizeAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(path, []byte(`{"streams": {"cam": {"url": "rtsp://x"}}}`), 0o600)
	cfg, _, err := Load(path)
	if err != nil || cfg.Streams["cam"].URL != "rtsp://x" {
		t.Fatalf("Load = %+v, %v", cfg, err)
	}
	if _, _, err := Load(filepath.Join(t.TempDir(), "missing.json")); !os.IsNotExist(err) {
		t.Fatalf("missing file: %v", err)
	}
}

func TestShippedConfigIsValid(t *testing.T) {
	_, warnings, err := Load("../../config.json")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("config.json: %v %v", err, warnings)
	}
}

// Config files of earlier versions: "broadcast" and "on_demand".
func TestLegacyBroadcast(t *testing.T) {
	cfg, warnings, err := Parse([]byte(`{"streams": {"H264_AAC": {"on_demand": false, "url": "rtsp://cam/1",
	  "broadcast": {"enable": true, "url": "rtmp://a.rtmp.youtube.com/live2/KEY"}}}}`))
	if err != nil || len(warnings) != 0 {
		t.Fatal(err, warnings)
	}
	if p := cfg.Streams["H264_AAC"].Push; len(p) != 1 || p[0] != "rtmp://a.rtmp.youtube.com/live2/KEY" {
		t.Fatalf("push = %q", p)
	}
	cfg, _, _ = Parse([]byte(`{"streams": {"cam": {"url": "rtsp://cam/1", "broadcast": {"enable": false, "url": "rtmp://x/live/k"}}}}`))
	if len(cfg.Streams["cam"].Push) != 0 {
		t.Fatal("disabled broadcast pushed")
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"rtmp://a.rtmp.youtube.com/live2/abcd-efgh-ijkl":  "rtmp://a.rtmp.youtube.com/live2/••••ijkl",
		"rtmps://live-api-s.facebook.com:443/rtmp/FB-123": "rtmps://live-api-s.facebook.com:443/rtmp/••••-123",
		"rtmp://server/app/key":                           "rtmp://server/app/••••",
		"rtsp://admin:secret@10.0.0.2/stream1":            "rtsp://admin:xxxxx@10.0.0.2/stream1",
		"rtsp://10.0.0.2/stream1":                         "rtsp://10.0.0.2/stream1",
	} {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%q) = %q, want %q", in, got, want)
		}
	}
}
