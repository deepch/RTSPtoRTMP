// Package config loads the server settings and the list of RTSP streams
// with the RTMP servers each one is pushed to.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
)

// Config is the content of config.json.
type Config struct {
	Server  Server            `json:"server"`
	Streams map[string]Stream `json:"streams"`
}

// Server holds the HTTP settings of the status page.
type Server struct {
	// HTTPPort is the listen address, ":8083" or "127.0.0.1:8083".
	// A bare port such as "8083" is accepted too.
	HTTPPort string `json:"http_port"`
	// CrossOriginDomains lists origins allowed to read the status API
	// from other sites (CORS). Empty means any origin.
	CrossOriginDomains []string `json:"cross_origin_domains"`
}

// Audio modes: what the RTMP server gets as audio.
const (
	// AudioAuto sends the camera's AAC, or silence when the camera has
	// none or another codec. Services like YouTube need an audio track.
	AudioAuto = "auto"
	// AudioCamera sends the camera's AAC, or no audio track.
	AudioCamera = "camera"
	// AudioSilent always sends silence.
	AudioSilent = "silent"
	// AudioNone sends video only.
	AudioNone = "none"
)

// Stream describes one RTSP source and where it is pushed.
type Stream struct {
	URL string `json:"url"`
	// Push lists the RTMP servers: rtmp:// or rtmps://, with the stream
	// key in the path.
	Push []string `json:"push"`
	// Broadcast is the single target of earlier versions; it is added to
	// Push when enabled.
	Broadcast *Broadcast `json:"broadcast,omitempty"`
	// Audio is AudioAuto (default), AudioCamera, AudioSilent or AudioNone.
	Audio string `json:"audio"`
	Debug bool   `json:"debug"`
	// UDP asks the camera for RTP over UDP instead of TCP.
	UDP bool `json:"udp"`
	// InsecureTLS accepts any certificate for rtsps:// (self-signed cameras).
	InsecureTLS bool `json:"insecure_tls"`
	// OnDemand of earlier versions is ignored: a pushed stream is always
	// on. Kept so old files load without a warning.
	OnDemand bool `json:"on_demand"`
}

// Broadcast is the "broadcast" object of earlier versions.
type Broadcast struct {
	Enable bool   `json:"enable"`
	URL    string `json:"url"`
}

// DefaultAddr is used when no listen address is configured.
const DefaultAddr = ":8083"

// Load reads and validates a JSON config file. Unknown keys are not an
// error, they are returned as warnings so a typo does not go unnoticed.
func Load(path string) (*Config, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return Parse(data)
}

// Parse decodes and validates config JSON.
func Parse(data []byte) (*Config, []string, error) {
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, nil, fmt.Errorf("config: %w", err)
	}
	var warnings []string
	strict := json.NewDecoder(bytes.NewReader(data))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&Config{}); err != nil {
		warnings = append(warnings, "config: "+err.Error())
	}
	if err := cfg.Normalize(); err != nil {
		return nil, warnings, err
	}
	return &cfg, warnings, nil
}

// Normalize fills defaults and checks the values.
func (c *Config) Normalize() error {
	c.Server.HTTPPort = NormalizeAddr(c.Server.HTTPPort)
	if c.Streams == nil {
		c.Streams = map[string]Stream{}
	}
	var errs []error
	for name, st := range c.Streams {
		if strings.TrimSpace(name) == "" {
			errs = append(errs, errors.New("config: stream with empty name"))
		}
		if strings.TrimSpace(st.URL) == "" {
			errs = append(errs, fmt.Errorf("config: stream %q has no url", name))
		}
		if b := st.Broadcast; b != nil && b.Enable && b.URL != "" && !slices.Contains(st.Push, b.URL) {
			st.Push = append(st.Push, b.URL)
		}
		for _, p := range st.Push {
			if u, err := url.Parse(p); err != nil || (u.Scheme != "rtmp" && u.Scheme != "rtmps") || u.Host == "" {
				errs = append(errs, fmt.Errorf("config: stream %q: push %q is not an rtmp:// or rtmps:// URL", name, Redact(p)))
			}
		}
		switch st.Audio {
		case "":
			st.Audio = AudioAuto
		case AudioAuto, AudioCamera, AudioSilent, AudioNone:
		default:
			errs = append(errs, fmt.Errorf("config: stream %q: audio %q must be auto, camera, silent or none", name, st.Audio))
		}
		c.Streams[name] = st
	}
	return errors.Join(errs...)
}

// Redact hides the password of an RTSP URL and the stream key of an RTMP
// URL (all but the last 4 characters of the last path element), for logs
// and the status page.
func Redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(invalid URL)"
	}
	if _, ok := u.User.Password(); ok {
		u.User = url.UserPassword(u.User.Username(), "xxxxx")
	}
	if u.Scheme == "rtmp" || u.Scheme == "rtmps" {
		dir, key := path.Split(u.Path)
		if len(key) > 4 {
			key = strings.Repeat("•", 4) + key[len(key)-4:]
		} else if key != "" {
			key = strings.Repeat("•", 4)
		}
		u.Path = dir + key
		u.RawQuery = ""
	}
	s, _ := url.PathUnescape(u.String())
	return s
}

// NormalizeAddr turns "8083" into ":8083" and "" into DefaultAddr.
func NormalizeAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return DefaultAddr
	}
	if !strings.Contains(addr, ":") {
		return ":" + addr
	}
	return addr
}
