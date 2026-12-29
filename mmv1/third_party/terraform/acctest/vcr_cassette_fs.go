package acctest

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"go.yaml.in/yaml/v4"
	"gopkg.in/dnaeon/go-vcr.v4/pkg/cassette"
)

const emptyV2CassetteYAML = "---\nversion: 2\ninteractions: []\n"

// v1Cassette mirrors the YAML schema written by github.com/dnaeon/go-vcr v1.x
// so existing v1 cassettes can be converted in-memory to v2 format on read.
type v1Cassette struct {
	Version      int              `yaml:"version"`
	Interactions []*v1Interaction `yaml:"interactions"`
}

type v1Interaction struct {
	Request  v1Request  `yaml:"request"`
	Response v1Response `yaml:"response"`
}

type v1Request struct {
	Body    string      `yaml:"body"`
	Form    url.Values  `yaml:"form"`
	Headers http.Header `yaml:"headers"`
	URL     string      `yaml:"url"`
	Method  string      `yaml:"method"`
}

type v1Response struct {
	Body     string      `yaml:"body"`
	Headers  http.Header `yaml:"headers"`
	Status   string      `yaml:"status"`
	Code     int         `yaml:"code"`
	Duration string      `yaml:"duration"`
}

// vcrCassetteFS wraps a cassette.FS to preserve backwards compatibility during
// the go-vcr v1 -> v4 transition:
//   - On ReadFile: native v2 cassettes are passed through untouched; v1
//     cassettes are converted in-memory to v2 format; missing cassettes in
//     REPLAYING mode synthesize an empty v2 cassette (matching v1 behavior for
//     zero-HTTP tests while still failing with ErrInteractionNotFound if any
//     HTTP request is attempted).
//   - On WriteFile: in RECORDING mode, skips writing a cassette file when zero
//     non-discarded interactions were recorded (matching v1 behavior).
type vcrCassetteFS struct {
	base                 cassette.FS
	allowMissingOnRead   bool
	skipEmptySave        bool
	hasSavedInteractions atomic.Bool
}

// NewVcrCassetteFS returns a cassette.FS that transparently converts go-vcr v1
// cassettes to v2 format on read while passing native v2 cassettes through
// unchanged. If base is nil, cassette.NewDiskFS() is used.
func NewVcrCassetteFS(base cassette.FS) cassette.FS {
	return newVcrCassetteFS(base, false, false)
}

func newVcrCassetteFS(base cassette.FS, allowMissingOnRead bool, skipEmptySave bool) *vcrCassetteFS {
	if base == nil {
		base = cassette.NewDiskFS()
	}
	return &vcrCassetteFS{
		base:               base,
		allowMissingOnRead: allowMissingOnRead,
		skipEmptySave:      skipEmptySave,
	}
}

func (fs *vcrCassetteFS) markInteractionSaved() {
	fs.hasSavedInteractions.Store(true)
}

func (fs *vcrCassetteFS) IsFileExists(name string) bool {
	if fs.allowMissingOnRead {
		return true
	}
	return fs.base.IsFileExists(name)
}

func (fs *vcrCassetteFS) ReadFile(name string) ([]byte, error) {
	data, err := fs.base.ReadFile(name)
	if err != nil {
		if fs.allowMissingOnRead && errors.Is(err, os.ErrNotExist) {
			return []byte(emptyV2CassetteYAML), nil
		}
		return nil, err
	}

	if hasV2Header(data) {
		return data, nil
	}

	var old v1Cassette
	if err := yaml.Unmarshal(data, &old); err != nil {
		return nil, err
	}
	if old.Version != 1 {
		return data, nil
	}

	v2, err := convertV1Cassette(&old)
	if err != nil {
		return nil, err
	}
	// Release original bytes and intermediate v1 structures before marshaling
	// to reduce peak memory usage on large cassettes.
	data = nil
	old = v1Cassette{}

	return yaml.Marshal(v2)
}

func (fs *vcrCassetteFS) WriteFile(name string, data []byte) error {
	if fs.skipEmptySave && !fs.hasSavedInteractions.Load() {
		return nil
	}
	return fs.base.WriteFile(name, data)
}

// hasV2Header checks whether data begins with a top-level YAML `version: 2`
// entry before `interactions:`. It scans only the header lines so large native
// v2 cassettes avoid redundant YAML unmarshaling and re-marshaling.
// cassette.LoadWithFS still performs full YAML validation on the returned bytes.
func hasV2Header(data []byte) bool {
	rest := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})

	const maxHeaderLines = 64
	for lines := 0; len(rest) > 0 && lines < maxHeaderLines; lines++ {
		var line []byte
		if idx := bytes.IndexByte(rest, '\n'); idx >= 0 {
			line = rest[:idx]
			rest = rest[idx+1:]
		} else {
			line = rest
			rest = nil
		}
		line = bytes.TrimSuffix(line, []byte("\r"))

		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 || trimmed[0] == '#' {
			continue
		}
		if bytes.Equal(trimmed, []byte("---")) ||
			bytes.HasPrefix(trimmed, []byte("--- ")) ||
			bytes.HasPrefix(trimmed, []byte("---\t")) {
			after := bytes.TrimSpace(trimmed[3:])
			if len(after) == 0 || after[0] == '#' {
				continue
			}
			return false
		}
		if bytes.HasPrefix(line, []byte("interactions:")) {
			return false
		}
		if bytes.HasPrefix(line, []byte("version:")) {
			val := bytes.TrimSpace(line[len("version:"):])
			if hashIdx := bytes.IndexByte(val, '#'); hashIdx > 0 && (val[hashIdx-1] == ' ' || val[hashIdx-1] == '\t') {
				val = bytes.TrimSpace(val[:hashIdx])
			}
			return bytes.Equal(val, []byte("2"))
		}
		return false
	}
	return false
}

func convertV1Cassette(old *v1Cassette) (*cassette.Cassette, error) {
	interactions := make([]*cassette.Interaction, 0, len(old.Interactions))
	for _, oldInteraction := range old.Interactions {
		if oldInteraction == nil {
			continue
		}

		var duration time.Duration
		if oldInteraction.Response.Duration != "" {
			d, err := time.ParseDuration(oldInteraction.Response.Duration)
			if err != nil {
				return nil, fmt.Errorf("invalid v1 interaction %d duration %q: %w", len(interactions), oldInteraction.Response.Duration, err)
			}
			duration = d
		}

		contentLength := int64(len(oldInteraction.Response.Body))
		if oldInteraction.Request.Method == http.MethodHead {
			if hdr := oldInteraction.Response.Headers.Get("Content-Length"); hdr != "" {
				if cl, err := strconv.ParseInt(hdr, 10, 64); err == nil {
					contentLength = cl
				}
			}
		}

		var host string
		if u, err := url.Parse(oldInteraction.Request.URL); err == nil {
			host = u.Host
		}
		if host == "" {
			host = oldInteraction.Request.Headers.Get("Host")
		}

		interactions = append(interactions, &cassette.Interaction{
			ID: len(interactions),
			Request: cassette.Request{
				Proto:         "HTTP/1.1",
				ProtoMajor:    1,
				ProtoMinor:    1,
				ContentLength: int64(len(oldInteraction.Request.Body)),
				Host:          host,
				Body:          oldInteraction.Request.Body,
				Form:          oldInteraction.Request.Form,
				Headers:       oldInteraction.Request.Headers,
				URL:           oldInteraction.Request.URL,
				Method:        oldInteraction.Request.Method,
			},
			Response: cassette.Response{
				Proto:         "HTTP/1.0",
				ProtoMajor:    1,
				ProtoMinor:    0,
				ContentLength: contentLength,
				Body:          oldInteraction.Response.Body,
				Headers:       oldInteraction.Response.Headers,
				Status:        oldInteraction.Response.Status,
				Code:          oldInteraction.Response.Code,
				Duration:      duration,
			},
		})
	}

	return &cassette.Cassette{
		Version:      cassette.CassetteFormatVersion,
		Interactions: interactions,
	}, nil
}
