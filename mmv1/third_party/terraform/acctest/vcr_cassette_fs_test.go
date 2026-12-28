package acctest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"
	"gopkg.in/dnaeon/go-vcr.v4/pkg/cassette"
	"gopkg.in/dnaeon/go-vcr.v4/pkg/recorder"
)

type memoryFS struct {
	mu      sync.RWMutex
	files   map[string][]byte
	readErr map[string]error
	writes  int
}

func newMemoryFS() *memoryFS {
	return &memoryFS{
		files:   make(map[string][]byte),
		readErr: make(map[string]error),
	}
}

func (m *memoryFS) ReadFile(name string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if err, ok := m.readErr[name]; ok {
		return nil, err
	}
	data, ok := m.files[name]
	if !ok {
		return nil, &os.PathError{Op: "open", Path: name, Err: os.ErrNotExist}
	}
	out := make([]byte, len(data))
	copy(out, data)
	return out, nil
}

func (m *memoryFS) WriteFile(name string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes++
	out := make([]byte, len(data))
	copy(out, data)
	m.files[name] = out
	return nil
}

func (m *memoryFS) IsFileExists(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.files[name]
	return ok
}

func TestHasV2Header(t *testing.T) {
	cases := []struct {
		name string
		data string
		want bool
	}{
		{
			name: "standard v2 cassette",
			data: "---\nversion: 2\ninteractions: []\n",
			want: true,
		},
		{
			name: "v2 with BOM, CRLF, comments, inline comment",
			data: "\xef\xbb\xbf# leading comment\r\n--- # doc start\r\n\r\nversion: 2 # native\r\ninteractions: []\r\n",
			want: true,
		},
		{
			name: "v2 with tab before inline comment",
			data: "version: 2\t# comment\ninteractions: []\n",
			want: true,
		},
		{
			name: "standard v1 cassette",
			data: "---\nversion: 1\ninteractions: []\n",
			want: false,
		},
		{
			name: "v2 with interactions before version falls back to yaml parser",
			data: "---\ninteractions: []\nversion: 2\n",
			want: false,
		},
		{
			name: "version 20 is not version 2",
			data: "---\nversion: 20\ninteractions: []\n",
			want: false,
		},
		{
			name: "hash without whitespace is part of scalar",
			data: "---\nversion: 2#notcomment\ninteractions: []\n",
			want: false,
		},
		{
			name: "indented version key is not top-level",
			data: "---\n  version: 2\n",
			want: false,
		},
		{
			name: "inline value on doc marker line falls back",
			data: "--- version: 2\n",
			want: false,
		},
		{
			name: "unknown top-level key before version falls back",
			data: "---\nmu: {}\nversion: 2\n",
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasV2Header([]byte(tc.data)); got != tc.want {
				t.Errorf("hasV2Header(%q) = %v, want %v", tc.data, got, tc.want)
			}
		})
	}
}

func TestVcrCassetteFS_ConvertsV1Cassette(t *testing.T) {
	v1YAML := `---
version: 1
mu: {}
interactions:
- request:
    body: ""
    form: {}
    headers:
      X-Goog-Api-Version:
      - "2026-11-01"
    url: https://compute.googleapis.com/compute/v1/projects/p/zones/us-central1-a/instances/vm?alt=json&prettyPrint=false
    method: GET
  response:
    body: '{"name":"vm"}'
    headers:
      Content-Type:
      - application/json
      Vary:
      - Origin
      - X-Origin
    status: 200 OK
    code: 200
    duration: ""
- request:
    body: ""
    form: {}
    headers: {}
    url: https://storage.googleapis.com/my-bucket/my-object
    method: HEAD
  response:
    body: ""
    headers:
      Content-Length:
      - "12345"
    status: 200 OK
    code: 200
    duration: "150ms"
- request:
    body: ""
    form: {}
    headers: {}
    url: https://storage.googleapis.com/my-bucket/no-cl
    method: HEAD
  response:
    body: ""
    headers: {}
    status: 200 OK
    code: 200
    duration: ""
- null
- request:
    body: !!binary |
      /wD+/w==
    form:
      k:
      - "yes"
      - "010"
    headers:
      Content-Type:
      - application/octet-stream
    url: https://storage.googleapis.com/upload/object
    method: POST
  response:
    body: !!binary |
      AAEC/f7/
    headers:
      X-Yaml-Scalar:
      - "no"
      - "2026-01-01"
    status: 201 Created
    code: 201
    duration: ""
- request:
    body: ""
    form: {}
    headers: {}
    url: https://example.com/empty
    method: DELETE
  response:
    body: ""
    headers: {}
    status: 204 No Content
    code: 204
    duration: ""
`

	mem := newMemoryFS()
	mem.files["test.yaml"] = []byte(v1YAML)
	fs := NewVcrCassetteFS(mem)

	c, err := cassette.LoadWithFS("test", fs)
	if err != nil {
		t.Fatalf("LoadWithFS failed: %v", err)
	}

	if c.Version != cassette.CassetteFormatVersion {
		t.Fatalf("Version = %d, want %d", c.Version, cassette.CassetteFormatVersion)
	}
	if len(c.Interactions) != 5 {
		t.Fatalf("len(Interactions) = %d, want 5 (nil entry should be skipped)", len(c.Interactions))
	}

	// Verify sequential gap-free IDs.
	for idx, inter := range c.Interactions {
		if inter.ID != idx {
			t.Errorf("Interactions[%d].ID = %d, want %d", idx, inter.ID, idx)
		}
	}

	// Interaction 0: GET with empty duration.
	i0 := c.Interactions[0]
	if i0.Request.Proto != "HTTP/1.1" || i0.Request.ProtoMajor != 1 || i0.Request.ProtoMinor != 1 {
		t.Errorf("i0 Request proto = %q %d.%d, want HTTP/1.1 1.1", i0.Request.Proto, i0.Request.ProtoMajor, i0.Request.ProtoMinor)
	}
	if i0.Request.Host != "compute.googleapis.com" {
		t.Errorf("i0 Request.Host = %q, want compute.googleapis.com", i0.Request.Host)
	}
	if i0.Response.Proto != "HTTP/1.0" || i0.Response.ProtoMajor != 1 || i0.Response.ProtoMinor != 0 {
		t.Errorf("i0 Response proto = %q %d.%d, want HTTP/1.0 1.0", i0.Response.Proto, i0.Response.ProtoMajor, i0.Response.ProtoMinor)
	}
	if i0.Response.ContentLength != int64(len(`{"name":"vm"}`)) {
		t.Errorf("i0 Response.ContentLength = %d, want %d", i0.Response.ContentLength, len(`{"name":"vm"}`))
	}
	if i0.Response.Duration != 0 {
		t.Errorf("i0 Response.Duration = %v, want 0", i0.Response.Duration)
	}
	if len(i0.Response.Headers["Vary"]) != 2 {
		t.Errorf("i0 Vary headers = %v, want 2 entries", i0.Response.Headers["Vary"])
	}

	// Interaction 1: HEAD with Content-Length header and non-empty duration.
	i1 := c.Interactions[1]
	if i1.Response.ContentLength != 12345 {
		t.Errorf("i1 HEAD Response.ContentLength = %d, want 12345", i1.Response.ContentLength)
	}
	if i1.Response.Duration != 150*time.Millisecond {
		t.Errorf("i1 Response.Duration = %v, want 150ms", i1.Response.Duration)
	}

	// Interaction 2: HEAD without Content-Length header falls back to len(body)==0.
	i2 := c.Interactions[2]
	if i2.Response.ContentLength != 0 {
		t.Errorf("i2 HEAD Response.ContentLength = %d, want 0", i2.Response.ContentLength)
	}

	// Interaction 3: Binary request & response bodies + YAML 1.1 scalar strings.
	i3 := c.Interactions[3]
	wantReqBin := []byte{0xff, 0x00, 0xfe, 0xff}
	wantRespBin := []byte{0x00, 0x01, 0x02, 0xfd, 0xfe, 0xff}
	if !bytes.Equal([]byte(i3.Request.Body), wantReqBin) {
		t.Errorf("i3 Request.Body = %x, want %x", []byte(i3.Request.Body), wantReqBin)
	}
	if i3.Request.ContentLength != int64(len(wantReqBin)) {
		t.Errorf("i3 Request.ContentLength = %d, want %d", i3.Request.ContentLength, len(wantReqBin))
	}
	if !bytes.Equal([]byte(i3.Response.Body), wantRespBin) {
		t.Errorf("i3 Response.Body = %x, want %x", []byte(i3.Response.Body), wantRespBin)
	}
	if i3.Response.ContentLength != int64(len(wantRespBin)) {
		t.Errorf("i3 Response.ContentLength = %d, want %d", i3.Response.ContentLength, len(wantRespBin))
	}
	if got := i3.Request.Form["k"]; len(got) != 2 || got[0] != "yes" || got[1] != "010" {
		t.Errorf("i3 Request.Form[k] = %v, want [yes 010]", got)
	}
	if got := i3.Response.Headers["X-Yaml-Scalar"]; len(got) != 2 || got[0] != "no" || got[1] != "2026-01-01" {
		t.Errorf("i3 Response.Headers[X-Yaml-Scalar] = %v, want [no 2026-01-01]", got)
	}

	// Interaction 4: 204 No Content.
	i4 := c.Interactions[4]
	if i4.Response.Code != 204 || i4.Response.ContentLength != 0 || i4.Response.Body != "" {
		t.Errorf("i4 204 response mismatch: %+v", i4.Response)
	}
}

func TestVcrCassetteFS_NativeV2PassThrough(t *testing.T) {
	v2YAML := `---
version: 2
interactions:
- id: 0
  request:
    proto: HTTP/2.0
    proto_major: 2
    proto_minor: 0
    content_length: 0
    host: example.com
    url: https://example.com/v2
    method: GET
  response:
    proto: HTTP/2.0
    proto_major: 2
    proto_minor: 0
    transfer_encoding:
    - chunked
    content_length: -1
    uncompressed: true
    body: hello
    headers:
      Content-Type:
      - text/plain
    status: 200 OK
    code: 200
    duration: 0s
`

	reorderedV2YAML := `---
interactions:
- id: 0
  request:
    proto: HTTP/2.0
    proto_major: 2
    proto_minor: 0
    content_length: 0
    host: example.com
    url: https://example.com/v2
    method: GET
  response:
    proto: HTTP/2.0
    proto_major: 2
    proto_minor: 0
    content_length: -1
    uncompressed: true
    body: hello
    headers: {}
    status: 200 OK
    code: 200
    duration: 0s
version: 2
`

	for _, tc := range []struct {
		name string
		yaml string
	}{
		{"fast path header", v2YAML},
		{"reordered keys fallback", reorderedV2YAML},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mem := newMemoryFS()
			mem.files["v2.yaml"] = []byte(tc.yaml)
			fs := NewVcrCassetteFS(mem)

			// Verify raw bytes are returned untouched.
			gotBytes, err := fs.ReadFile("v2.yaml")
			if err != nil {
				t.Fatalf("ReadFile failed: %v", err)
			}
			if string(gotBytes) != tc.yaml {
				t.Fatalf("native v2 bytes were modified by shim")
			}

			c, err := cassette.LoadWithFS("v2", fs)
			if err != nil {
				t.Fatalf("LoadWithFS failed: %v", err)
			}
			if len(c.Interactions) != 1 {
				t.Fatalf("len(Interactions) = %d, want 1", len(c.Interactions))
			}
			resp := c.Interactions[0].Response
			if resp.Proto != "HTTP/2.0" || resp.ProtoMajor != 2 || resp.ContentLength != -1 || !resp.Uncompressed {
				t.Errorf("native v2 fields not preserved: %+v", resp)
			}
		})
	}
}

func TestVcrCassetteFS_Errors(t *testing.T) {
	t.Run("unsupported version returns ErrUnsupportedCassetteFormat", func(t *testing.T) {
		mem := newMemoryFS()
		mem.files["v3.yaml"] = []byte("---\nversion: 3\ninteractions: []\n")
		_, err := cassette.LoadWithFS("v3", NewVcrCassetteFS(mem))
		if !errors.Is(err, cassette.ErrUnsupportedCassetteFormat) {
			t.Fatalf("err = %v, want ErrUnsupportedCassetteFormat", err)
		}
	})

	t.Run("malformed YAML returns error", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			yaml string
		}{
			{"without v2 header", ":\n\t[unclosed"},
			{"with v2 header", "---\nversion: 2\ninteractions: [unclosed\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				mem := newMemoryFS()
				mem.files["bad.yaml"] = []byte(tc.yaml)
				if _, err := cassette.LoadWithFS("bad", NewVcrCassetteFS(mem)); err == nil {
					t.Fatalf("expected error for malformed YAML, got nil")
				}
			})
		}
	})

	t.Run("invalid v1 duration returns error", func(t *testing.T) {
		mem := newMemoryFS()
		mem.files["bad_dur.yaml"] = []byte(`---
version: 1
interactions:
- request:
    url: https://example.com/
    method: GET
  response:
    body: ""
    status: 200 OK
    code: 200
    duration: "not-a-duration"
`)
		if _, err := cassette.LoadWithFS("bad_dur", NewVcrCassetteFS(mem)); err == nil {
			t.Fatalf("expected error for invalid v1 duration, got nil")
		}
	})

	t.Run("non-NotExist error propagated even with allowMissingOnRead", func(t *testing.T) {
		mem := newMemoryFS()
		mem.readErr["denied.yaml"] = os.ErrPermission
		fs := newVcrCassetteFS(mem, true, false)
		_, err := cassette.LoadWithFS("denied", fs)
		if !errors.Is(err, os.ErrPermission) {
			t.Fatalf("err = %v, want os.ErrPermission", err)
		}
	})
}

func TestHandleVCRConfiguration_MissingCassetteInReplayingMode(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VCR_PATH", dir)
	t.Setenv("VCR_MODE", "REPLAYING")

	var liveCalls atomic.Int32
	fakeTransport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		liveCalls.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("live"))}, nil
	})

	poll, sleep, rt, diags := HandleVCRConfiguration(context.Background(), "TestMissingCassette", fakeTransport, 10*time.Second, time.Second)
	if diags.HasError() {
		t.Fatalf("HandleVCRConfiguration returned unexpected error for missing cassette: %v", diags)
	}
	if poll != time.Millisecond || sleep != time.Millisecond {
		t.Errorf("poll=%v sleep=%v, want 1ms", poll, sleep)
	}

	// Zero-HTTP tests succeed without making any requests.
	// Any HTTP request must fail with ErrInteractionNotFound and never hit live transport.
	req, err := http.NewRequest(http.MethodGet, "https://example.com/test", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = rt.RoundTrip(req)
	if !errors.Is(err, cassette.ErrInteractionNotFound) {
		t.Fatalf("RoundTrip err = %v, want ErrInteractionNotFound", err)
	}
	if liveCalls.Load() != 0 {
		t.Fatalf("live transport called %d times, want 0", liveCalls.Load())
	}
}

func TestHandleVCRConfiguration_ZeroInteractionStopDoesNotWriteFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VCR_PATH", dir)
	t.Setenv("VCR_MODE", "RECORDING")

	_, _, rt, diags := HandleVCRConfiguration(context.Background(), "TestZeroInteractions", nil, 10*time.Second, time.Second)
	if diags.HasError() {
		t.Fatalf("HandleVCRConfiguration error: %v", diags)
	}

	rec, ok := rt.(*recorder.Recorder)
	if !ok {
		t.Fatalf("expected *recorder.Recorder, got %T", rt)
	}
	if err := rec.Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	cassettePath := filepath.Join(dir, "TestZeroInteractions.yaml")
	if _, err := os.Stat(cassettePath); !os.IsNotExist(err) {
		t.Fatalf("expected no cassette file for 0 interactions, stat err = %v", err)
	}
}

func TestHandleVCRConfiguration_DiscardAllInteractionsDoesNotWriteFile(t *testing.T) {
	mem := newMemoryFS()
	fs := newVcrCassetteFS(mem, false, true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	rec, err := recorder.New("discard_all",
		recorder.WithMode(recorder.ModeRecordOnly),
		recorder.WithFS(fs),
		recorder.WithSkipRequestLatency(true),
		recorder.WithHook(func(i *cassette.Interaction) error {
			i.DiscardOnSave = true
			if !i.DiscardOnSave {
				fs.markInteractionSaved()
			}
			return nil
		}, recorder.BeforeSaveHook),
	)
	if err != nil {
		t.Fatalf("recorder.New failed: %v", err)
	}

	resp, err := rec.GetDefaultClient().Get(srv.URL)
	if err != nil {
		t.Fatalf("GET failed: %v", err)
	}
	_ = resp.Body.Close()

	if err := rec.Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if mem.writes != 0 {
		t.Fatalf("expected 0 writes when all interactions discarded, got %d", mem.writes)
	}
}

func TestHandleVCRConfiguration_RecordZeroesDurationAndSkipsLatency(t *testing.T) {
	dir := t.TempDir()

	// Use a 200ms delay in the server to verify recording does NOT double the latency.
	const serverDelay = 200 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(serverDelay)
		switch r.Method {
		case http.MethodHead:
			w.Header().Set("Content-Length", "42")
			w.WriteHeader(http.StatusOK)
		case http.MethodPost:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"hello":"world"}`))
		}
	}))
	defer srv.Close()

	// 1. Record with HandleVCRConfiguration (also exercises nil rndTripper fallback).
	t.Setenv("VCR_PATH", dir)
	t.Setenv("VCR_MODE", "RECORDING")

	_, _, rt, diags := HandleVCRConfiguration(context.Background(), "TestRecordReplay/sub", nil, 10*time.Second, time.Second)
	if diags.HasError() {
		t.Fatalf("HandleVCRConfiguration (RECORDING) error: %v", diags)
	}

	client := &http.Client{Transport: rt}
	start := time.Now()
	resp, err := client.Get(srv.URL + "/item?alt=json&prettyPrint=false")
	if err != nil {
		t.Fatalf("GET failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	elapsed := time.Since(start)
	if string(body) != `{"hello":"world"}` {
		t.Fatalf("GET body = %q, want %q", body, `{"hello":"world"}`)
	}
	// Without WithSkipRequestLatency(true), v4 sleeps for the recorded serverDelay
	// again in ModeRecordOnly, taking >= 2*serverDelay (400ms).
	if elapsed >= 2*serverDelay {
		t.Fatalf("recording GET took %v (>= 2*%v); expected WithSkipRequestLatency(true) to avoid doubling latency", elapsed, serverDelay)
	}

	// Also record POST and HEAD.
	postReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/create", strings.NewReader(`{"a":1,"b":2}`))
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set("X-Goog-Api-Version", "2026-11-01")
	postResp, err := client.Do(postReq)
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	_ = postResp.Body.Close()

	headResp, err := client.Head(srv.URL + "/meta")
	if err != nil {
		t.Fatalf("HEAD failed: %v", err)
	}
	_ = headResp.Body.Close()

	if err := rt.(*recorder.Recorder).Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	// Verify saved YAML is v2 with duration: 0s.
	cassettePath := filepath.Join(dir, "TestRecordReplay_sub.yaml")
	raw, err := os.ReadFile(cassettePath)
	if err != nil {
		t.Fatalf("ReadFile saved cassette failed: %v", err)
	}
	var saved cassette.Cassette
	if err := yaml.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("yaml.Unmarshal saved cassette failed: %v", err)
	}
	if saved.Version != 2 {
		t.Fatalf("saved Version = %d, want 2", saved.Version)
	}
	if len(saved.Interactions) != 3 {
		t.Fatalf("saved len(Interactions) = %d, want 3", len(saved.Interactions))
	}
	for idx, inter := range saved.Interactions {
		if inter.Response.Duration != 0 {
			t.Errorf("saved Interactions[%d].Response.Duration = %v, want 0", idx, inter.Response.Duration)
		}
	}

	// 2. Replay saved v2 cassette with reordered JSON body and stripped query params.
	t.Setenv("VCR_MODE", "REPLAYING")
	_, _, replayRT, diags := HandleVCRConfiguration(context.Background(), "TestRecordReplay/sub", nil, 10*time.Second, time.Second)
	if diags.HasError() {
		t.Fatalf("HandleVCRConfiguration (REPLAYING) error: %v", diags)
	}
	replayClient := &http.Client{Transport: replayRT}

	// GET with only alt=json (prettyPrint omitted) must match recorded alt=json&prettyPrint=false.
	r1, err := replayClient.Get(srv.URL + "/item?alt=json")
	if err != nil {
		t.Fatalf("replay GET failed: %v", err)
	}
	b1, _ := io.ReadAll(r1.Body)
	_ = r1.Body.Close()
	if string(b1) != `{"hello":"world"}` {
		t.Fatalf("replay GET body = %q", b1)
	}

	// POST with reordered JSON keys.
	p2, _ := http.NewRequest(http.MethodPost, srv.URL+"/create", strings.NewReader(`{"b":2,"a":1}`))
	p2.Header.Set("Content-Type", "application/json")
	p2.Header.Set("X-Goog-Api-Version", "2026-11-01")
	r2, err := replayClient.Do(p2)
	if err != nil {
		t.Fatalf("replay POST failed: %v", err)
	}
	b2, _ := io.ReadAll(r2.Body)
	_ = r2.Body.Close()
	if string(b2) != `{"ok":true}` {
		t.Fatalf("replay POST body = %q", b2)
	}

	// HEAD preserves ContentLength.
	r3, err := replayClient.Head(srv.URL + "/meta")
	if err != nil {
		t.Fatalf("replay HEAD failed: %v", err)
	}
	_ = r3.Body.Close()
	if r3.ContentLength != 42 {
		t.Fatalf("replay HEAD ContentLength = %d, want 42", r3.ContentLength)
	}
}

func TestHandleVCRConfiguration_ReplaysV1CassetteWithoutLatencyAndConcurrently(t *testing.T) {
	dir := t.TempDir()
	// Include a huge 5s duration to prove WithSkipRequestLatency(true) skips sleeping.
	v1YAML := `---
version: 1
interactions:
- request:
    body: ""
    form: {}
    headers: {}
    url: https://example.com/a
    method: GET
  response:
    body: resp-a
    headers: {}
    status: 200 OK
    code: 200
    duration: "5s"
- request:
    body: ""
    form: {}
    headers: {}
    url: https://example.com/b
    method: GET
  response:
    body: resp-b
    headers: {}
    status: 200 OK
    code: 200
    duration: ""
- request:
    body: ""
    form: {}
    headers: {}
    url: https://example.com/head
    method: HEAD
  response:
    body: ""
    headers:
      Content-Length:
      - "999"
    status: 200 OK
    code: 200
    duration: "5s"
`
	if err := os.WriteFile(filepath.Join(dir, "TestV1Replay.yaml"), []byte(v1YAML), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("VCR_PATH", dir)
	t.Setenv("VCR_MODE", "REPLAYING")

	_, _, rt, diags := HandleVCRConfiguration(context.Background(), "TestV1Replay", nil, 10*time.Second, time.Second)
	if diags.HasError() {
		t.Fatalf("HandleVCRConfiguration error: %v", diags)
	}

	client := &http.Client{Transport: rt}
	start := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, 3)

	wg.Add(3)
	go func() {
		defer wg.Done()
		resp, err := client.Get("https://example.com/a")
		if err != nil {
			errs <- err
			return
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(b) != "resp-a" || resp.ContentLength != 6 || resp.Proto != "HTTP/1.0" {
			errs <- errors.New("unexpected response for /a")
		}
	}()
	go func() {
		defer wg.Done()
		resp, err := client.Get("https://example.com/b")
		if err != nil {
			errs <- err
			return
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(b) != "resp-b" || resp.ContentLength != 6 {
			errs <- errors.New("unexpected response for /b")
		}
	}()
	go func() {
		defer wg.Done()
		resp, err := client.Head("https://example.com/head")
		if err != nil {
			errs <- err
			return
		}
		_ = resp.Body.Close()
		if resp.ContentLength != 999 {
			errs <- errors.New("unexpected HEAD ContentLength")
		}
	}()
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed >= 2*time.Second {
		t.Fatalf("replay slept for recorded duration: elapsed = %v", elapsed)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
