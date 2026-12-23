package acctest_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"gopkg.in/dnaeon/go-vcr.v4/pkg/cassette"
)

func TestNewVcrMatcherFunc_canDetectMatches(t *testing.T) {

	// Everything should be determined as a match in this test
	cases := map[string]struct {
		httpRequest     requestDescription
		cassetteRequest requestDescription
	}{
		"matches POST requests with empty bodies": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{}",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{}",
			},
		},
		"matches POST requests with exact matching bodies": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{\"field\":\"value\"}",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{\"field\":\"value\"}",
			},
		},
		"matches GET requests when SendRequest adds alt=json but cassette has alt=json&prettyPrint=false": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/v1/projects/my-project/zones/us-central1-a/instances/my-instance",
				query:  "alt=json",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/v1/projects/my-project/zones/us-central1-a/instances/my-instance",
				query:  "alt=json&prettyPrint=false",
			},
		},
		"matches GET requests when both have alt and prettyPrint in different order": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/v1/projects/my-project/zones/us-central1-a/instances/my-instance",
				query:  "prettyPrint=false&alt=json",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/v1/projects/my-project/zones/us-central1-a/instances/my-instance",
				query:  "alt=json&prettyPrint=false",
			},
		},
		"matches POST requests with matching but re-ordered bodies, but only if Content-Type contains 'application/json'": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				headers: map[string]string{
					"Content-Type": "application/json",
				},
				body: "{\"field1\":\"value1\",\"field2\":\"value2\"}", // 1 before 2
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				headers: map[string]string{
					"Content-Type": "application/json",
				},
				body: "{\"field2\":\"value2\",\"field1\":\"value1\"}", // 2 before 1
			},
		},
		"matches requests with identical X-Goog-Api-Version headers": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/beta/projects/my-project/global/urlMaps/my-url-map",
				headers: map[string]string{
					"X-Goog-Api-Version": "2026-11-01",
				},
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/beta/projects/my-project/global/urlMaps/my-url-map",
				headers: map[string]string{
					"X-Goog-Api-Version": "2026-11-01",
				},
			},
		},
		"matches POST multipart/related requests with differing bodies": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "storage.googleapis.com",
				path:   "upload/storage/v1/b/my-bucket/o",
				headers: map[string]string{
					"Content-Type": "multipart/related; boundary=abc",
				},
				body: "--abc\r\ncontent-1\r\n--abc--",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "storage.googleapis.com",
				path:   "upload/storage/v1/b/my-bucket/o",
				headers: map[string]string{
					"Content-Type": "multipart/related; boundary=xyz",
				},
				body: "--xyz\r\ncontent-2\r\n--xyz--",
			},
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			// Make matcher
			ctx := context.Background()
			req := prepareHttpRequest(tc.httpRequest)
			cassetteReq := prepareCassetteRequest(tc.cassetteRequest)
			matcher := acctest.NewVcrMatcherFunc(ctx)

			// Act - use matcher
			matchDetected := matcher(req, cassetteReq)

			// Assert match
			if !matchDetected {
				t.Fatalf("expected matcher to match the requests")
			}
		})
	}
}

func TestNewVcrMatcherFunc_nilAndNoBodyHandling(t *testing.T) {
	ctx := context.Background()
	matcher := acctest.NewVcrMatcherFunc(ctx)

	newReq := func(body io.ReadCloser) *http.Request {
		return &http.Request{
			Method: http.MethodPost,
			URL: &url.URL{
				Scheme: "https",
				Host:   "example.com",
				Path:   "/foobar",
			},
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   body,
		}
	}

	emptyCassette := cassette.Request{
		Method: http.MethodPost,
		URL:    "https://example.com/foobar",
		Body:   "",
	}
	nonEmptyCassette := cassette.Request{
		Method: http.MethodPost,
		URL:    "https://example.com/foobar",
		Body:   `{"field":"value"}`,
	}

	t.Run("nil body matches empty cassette body", func(t *testing.T) {
		req := newReq(nil)
		if !matcher(req, emptyCassette) {
			t.Fatalf("expected nil body to match empty cassette body")
		}
		if req.Body != nil {
			t.Fatalf("expected req.Body to remain nil")
		}
	})

	t.Run("nil body does not match non-empty cassette body", func(t *testing.T) {
		req := newReq(nil)
		if matcher(req, nonEmptyCassette) {
			t.Fatalf("expected nil body not to match non-empty cassette body")
		}
	})

	t.Run("http.NoBody matches empty cassette body and stays http.NoBody", func(t *testing.T) {
		req := newReq(http.NoBody)
		if !matcher(req, emptyCassette) {
			t.Fatalf("expected http.NoBody to match empty cassette body")
		}
		if req.Body != http.NoBody {
			t.Fatalf("expected req.Body to remain http.NoBody")
		}
	})

	t.Run("http.NoBody does not match non-empty cassette body", func(t *testing.T) {
		req := newReq(http.NoBody)
		if matcher(req, nonEmptyCassette) {
			t.Fatalf("expected http.NoBody not to match non-empty cassette body")
		}
		if req.Body != http.NoBody {
			t.Fatalf("expected req.Body to remain http.NoBody")
		}
	})
}

func TestNewVcrMatcherFunc_canDetectMismatches(t *testing.T) {

	// All these cases are expected to end with no match detected
	cases := map[string]struct {
		httpRequest     requestDescription
		cassetteRequest requestDescription
	}{
		"requests using different schemes": {
			httpRequest: requestDescription{
				scheme: "http",
				method: "GET",
				host:   "example.com",
				path:   "foobar",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "example.com",
				path:   "foobar",
			},
		},
		"requests using different hosts": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "example.com",
				path:   "foobar",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "google.com",
				path:   "foobar",
			},
		},
		"requests using different paths": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "example.com",
				path:   "foobar1",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "example.com",
				path:   "foobar2",
			},
		},
		"requests with different methods": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{}",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "PUT",
				host:   "example.com",
				path:   "foobar",
				body:   "{}",
			},
		},
		"POST requests with different bodies": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{\"field\":\"value is ABCDEFG\"}",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{\"field\":\"value is MNLOP\"}",
			},
		},
		"requests with different non-standard query params do not match": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/v1/projects/my-project/zones/us-central1-a/instances/my-instance/detachDisk",
				query:  "deviceName=disk-1&alt=json",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/v1/projects/my-project/zones/us-central1-a/instances/my-instance/detachDisk",
				query:  "deviceName=disk-2&alt=json&prettyPrint=false",
			},
		},
		"POST requests with matching but re-ordered bodies aren't matching if Content-Type header is not 'application/json'": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				headers: map[string]string{
					"Content-Type": "foobar",
				},
				body: "{\"field1\":\"value1\",\"field2\":\"value2\"}", // 1 before 2
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				headers: map[string]string{
					"Content-Type": "foobar",
				},
				body: "{\"field2\":\"value2\",\"field1\":\"value1\"}", // 2 before 1
			},
		},
		"requests where HTTP request has X-Goog-Api-Version header and cassette does not": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/beta/projects/my-project/global/urlMaps/my-url-map",
				headers: map[string]string{
					"X-Goog-Api-Version": "2026-11-01",
				},
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/beta/projects/my-project/global/urlMaps/my-url-map",
			},
		},
		"requests where cassette has X-Goog-Api-Version header and HTTP request does not": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/beta/projects/my-project/global/urlMaps/my-url-map",
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/beta/projects/my-project/global/urlMaps/my-url-map",
				headers: map[string]string{
					"X-Goog-Api-Version": "2026-11-01",
				},
			},
		},
		"requests with different X-Goog-Api-Version headers": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/beta/projects/my-project/global/urlMaps/my-url-map",
				headers: map[string]string{
					"X-Goog-Api-Version": "2026-11-01",
				},
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "compute.googleapis.com",
				path:   "compute/beta/projects/my-project/global/urlMaps/my-url-map",
				headers: map[string]string{
					"X-Goog-Api-Version": "2026-05-01",
				},
			},
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			// Make matcher
			ctx := context.Background()
			req := prepareHttpRequest(tc.httpRequest)
			cassetteReq := prepareCassetteRequest(tc.cassetteRequest)
			matcher := acctest.NewVcrMatcherFunc(ctx)

			// Act - use matcher
			matchDetected := matcher(req, cassetteReq)

			// Assert match
			if matchDetected {
				t.Fatalf("expected matcher to not match the requests")
			}
		})
	}
}

// Currently there is no code to actively force the matcher to overlook differing User-Agent values.
// It isn't checked at any point in the matcher logic.
func TestNewVcrMatcherFunc_ignoresDifferentUserAgents(t *testing.T) {

	cases := map[string]struct {
		httpRequest     requestDescription
		cassetteRequest requestDescription
	}{
		"GET requests with different useragents are matched": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "example.com",
				path:   "foobar",
				headers: map[string]string{
					"User-Agent": "user-agent-HTTP",
				},
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "GET",
				host:   "example.com",
				path:   "foobar",
				headers: map[string]string{
					"User-Agent": "user-agent-CASSETTE",
				},
			},
		},
		"POST requests with identical bodies and different useragents are matched": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{\"field\":\"value\"}",
				headers: map[string]string{
					"User-Agent": "user-agent-HTTP",
				},
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{\"field\":\"value\"}",
				headers: map[string]string{
					"User-Agent": "user-agent-CASSETTE",
				},
			},
		},
		"POST requests with reordered but matching bodies and different useragents are matched if Content-Type contains 'application/json'": {
			httpRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{\"field1\":\"value1\",\"field2\":\"value2\"}",
				headers: map[string]string{
					"User-Agent":   "user-agent-HTTP",
					"Content-Type": "application/json",
				},
			},
			cassetteRequest: requestDescription{
				scheme: "https",
				method: "POST",
				host:   "example.com",
				path:   "foobar",
				body:   "{\"field2\":\"value2\",\"field1\":\"value1\"}",
				headers: map[string]string{
					"User-Agent":   "user-agent-CASSETTE",
					"Content-Type": "application/json",
				},
			},
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			// Make matcher
			ctx := context.Background()
			req := prepareHttpRequest(tc.httpRequest)
			cassetteReq := prepareCassetteRequest(tc.cassetteRequest)
			matcher := acctest.NewVcrMatcherFunc(ctx)

			// Act - use matcher
			matchDetected := matcher(req, cassetteReq)

			// Assert match
			if !matchDetected {
				t.Fatalf("expected matcher to match the requests")
			}
		})
	}
}

type requestDescription struct {
	scheme  string
	method  string
	host    string
	path    string
	body    string
	query   string
	headers map[string]string
}

func prepareHttpRequest(d requestDescription) *http.Request {
	url := &url.URL{
		Scheme:   d.scheme,
		Host:     d.host,
		Path:     d.path,
		RawQuery: d.query,
	}

	req := &http.Request{
		Method: d.method,
		URL:    url,
	}

	// Conditionally set a body
	if d.body != "" {
		body := io.NopCloser(bytes.NewBufferString(d.body))
		req.Body = body
	}
	// Conditionally set headers
	if len(d.headers) > 0 {
		req.Header = http.Header{}
		for k, v := range d.headers {
			req.Header.Set(k, v)
		}
	}

	return req
}

func prepareCassetteRequest(d requestDescription) cassette.Request {
	fullUrl := fmt.Sprintf("%s://%s/%s", d.scheme, d.host, d.path)
	if d.query != "" {
		fullUrl = fmt.Sprintf("%s?%s", fullUrl, d.query)
	}

	req := cassette.Request{
		Method: d.method,
		URL:    fullUrl,
	}

	// Conditionally set a body
	if d.body != "" {
		req.Body = d.body
	}
	// Conditionally set headers
	if len(d.headers) > 0 {
		req.Headers = http.Header{}
		for k, v := range d.headers {
			req.Headers.Add(k, v)
		}
	}

	return req
}

func TestIsVcrReplaying(t *testing.T) {
	cases := []struct {
		name     string
		vcrPath  string
		vcrMode  string
		expected bool
	}{
		{"empty", "", "", false},
		{"path only", "/tmp", "", false},
		{"mode recording", "/tmp", "RECORDING", false},
		{"mode replaying no path", "", "REPLAYING", false},
		{"mode replaying with path", "/tmp", "REPLAYING", true},
		{"mode other", "/tmp", "OTHER", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("VCR_PATH", tc.vcrPath)
			t.Setenv("VCR_MODE", tc.vcrMode)
			if got := acctest.IsVcrReplaying(); got != tc.expected {
				t.Errorf("IsVcrReplaying() = %v, expected %v", got, tc.expected)
			}
		})
	}
}

func TestRunVcrSubtest(t *testing.T) {
	origPath := os.Getenv("VCR_PATH")
	origMode := os.Getenv("VCR_MODE")
	defer func() {
		os.Setenv("VCR_PATH", origPath)
		os.Setenv("VCR_MODE", origMode)
	}()

	os.Setenv("VCR_PATH", "")
	os.Setenv("VCR_MODE", "")
	acctest.RunVcrSubtest(t, "disabled when not replaying", func(t *testing.T) {
		// Calling t.Parallel() here should not panic since RunVcrSubtest didn't call it
		t.Parallel()
	})

	os.Setenv("VCR_PATH", "/tmp")
	os.Setenv("VCR_MODE", "REPLAYING")
	acctest.RunVcrSubtest(t, "enabled when replaying", func(t *testing.T) {
		// In Go testing, calling t.Parallel() a second time on the same testing.T panics
		defer func() {
			r := recover()
			if r == nil {
				t.Errorf("expected panic when calling t.Parallel() a second time, but did not panic")
			}
		}()
		t.Parallel()
	})
}

func TestResolveTestFixturePaths(t *testing.T) {
	rootDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("eval symlinks on temp dir: %v", err)
	}
	sharedDir := filepath.Join(rootDir, "test-fixtures")
	svcDir := filepath.Join(rootDir, "services", "example")
	localDir := filepath.Join(svcDir, "test-fixtures")
	otherDir := filepath.Join(rootDir, "services", "other", "test-fixtures")

	for _, dir := range []string{sharedDir, localDir, otherDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	sharedCert := filepath.Join(sharedDir, "cert.pem")
	sharedKey := filepath.Join(sharedDir, "private-key.pem")
	localCert := filepath.Join(localDir, "local.pem")
	otherFile := filepath.Join(otherDir, "alt.pem")
	for _, f := range []string{sharedCert, sharedKey, localCert, otherFile} {
		if err := os.WriteFile(f, []byte("test"), 0o644); err != nil {
			t.Fatalf("write %s: %v", f, err)
		}
	}

	t.Chdir(svcDir)

	absSharedCert := filepath.ToSlash(sharedCert)
	absSharedKey := filepath.ToSlash(sharedKey)
	absOtherFile := filepath.ToSlash(otherFile)

	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "shared fixture in HCL file functions",
			in: `resource "test" "x" {
  cert = file("../../test-fixtures/cert.pem")
  key  = filebase64("../../test-fixtures/private-key.pem")
  hash = filesha256("../../test-fixtures/private-key.pem")
}`,
			want: fmt.Sprintf(`resource "test" "x" {
  cert = file(%q)
  key  = filebase64(%q)
  hash = filesha256(%q)
}`, absSharedCert, absSharedKey, absSharedKey),
		},
		{
			name: "dot-slash parent-relative fixture",
			in:   `cert = file("./../../test-fixtures/cert.pem")`,
			want: fmt.Sprintf(`cert = file(%q)`, absSharedCert),
		},
		{
			name: "sibling service fixture",
			in:   `cert = file("../other/test-fixtures/alt.pem")`,
			want: fmt.Sprintf(`cert = file(%q)`, absOtherFile),
		},
		{
			name: "attribute source path",
			in:   `source = "../../test-fixtures/cert.pem"`,
			want: fmt.Sprintf(`source = %q`, absSharedCert),
		},
		{
			name: "service-local fixtures unchanged",
			in: `a = file("test-fixtures/local.pem")
b = file("./test-fixtures/local.pem")`,
			want: `a = file("test-fixtures/local.pem")
b = file("./test-fixtures/local.pem")`,
		},
		{
			name: "absolute path unchanged",
			in:   `cert = file("/path/to/test-fixtures/cert.pem")`,
			want: `cert = file("/path/to/test-fixtures/cert.pem")`,
		},
		{
			name: "non-existent parent-relative fixture unchanged",
			in:   `cert = file("../../test-fixtures/missing.pem")`,
			want: `cert = file("../../test-fixtures/missing.pem")`,
		},
		{
			name: "separate quoted strings on same line unchanged",
			in:   `a = "../../other" # "test-fixtures/cert.pem"`,
			want: `a = "../../other" # "test-fixtures/cert.pem"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := acctest.ResolveTestFixturePaths(tc.in); got != tc.want {
				t.Errorf("ResolveTestFixturePaths() mismatch:\ngot:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}
