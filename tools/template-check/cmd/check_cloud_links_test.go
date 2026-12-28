package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
)

type rewriteHostTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t *rewriteHostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c := req.Clone(req.Context())
	c.URL.Scheme, c.URL.Host, c.Host = t.target.Scheme, t.target.Host, req.URL.Host
	return t.base.RoundTrip(c)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestExtractURLs(t *testing.T) {
	cases := []struct {
		name, line string
		want       []string
	}{
		{"cloud and docs", "See https://cloud.google.com/storage/docs and https://docs.cloud.google.com/compute/docs",
			[]string{"https://cloud.google.com/storage/docs", "https://docs.cloud.google.com/compute/docs"}},
		{"case, scheme, and fragment", "HTTP://CLOUD.GOOGLE.COM/Storage/Docs#Section",
			[]string{"https://cloud.google.com/Storage/Docs"}},
		{"trailing punctuation", `https://cloud.google.com/docs., "https://cloud.google.com/a", 'https://cloud.google.com/b'; ` + "`https://cloud.google.com/c`:",
			[]string{"https://cloud.google.com/docs", "https://cloud.google.com/a", "https://cloud.google.com/b", "https://cloud.google.com/c"}},
		{"markdown and autolink", "[d](https://cloud.google.com/run). <https://docs.cloud.google.com/iam> [https://cloud.google.com/x](https://cloud.google.com/x)",
			[]string{"https://cloud.google.com/run", "https://docs.cloud.google.com/iam", "https://cloud.google.com/x", "https://cloud.google.com/x"}},
		{"unmatched closers", "[p](https://cloud.google.com/k8s/node-auto-provisioning)-enabled **[s](https://cloud.google.com/s)** [s](https://cloud.google.com/s)(more) <https://cloud.google.com/a>-enabled **<https://cloud.google.com/b>** [m](https://cloud.google.com/missing)...",
			[]string{"https://cloud.google.com/k8s/node-auto-provisioning", "https://cloud.google.com/s", "https://cloud.google.com/s", "https://cloud.google.com/a", "https://cloud.google.com/b", "https://cloud.google.com/missing"}},
		{"balanced parens and brace", "(https://cloud.google.com/foo(bar)) (https://cloud.google.com/baz). {https://cloud.google.com/s}",
			[]string{"https://cloud.google.com/foo(bar)", "https://cloud.google.com/baz", "https://cloud.google.com/s"}},
		{"stray query and fragment chars", "https://cloud.google.com/api-keys?#bound https://cloud.google.com/deploy#--[no-]cpu. [l](https://docs.cloud.google.com/list#:~:text=list()%20ok).",
			[]string{"https://cloud.google.com/api-keys", "https://cloud.google.com/deploy", "https://docs.cloud.google.com/list"}},
		{"escaped go strings", `"see https://cloud.google.com/labels).\nNext" https://cloud.google.com/Policy#B\\)`,
			[]string{"https://cloud.google.com/labels", "https://cloud.google.com/Policy"}},
		{"query stripped, percent path, examples", "https://cloud.google.com/s?q=a%20b&p=%2Fc%ff https://cloud.google.com/a%20b%2Fc%ff https://cloud.google.com/workflows/examples Visit https://cloud.google.com.",
			[]string{"https://cloud.google.com/s", "https://cloud.google.com/a%20b%2Fc%ff", "https://cloud.google.com/workflows/examples", "https://cloud.google.com"}},
		{"explicit ports rejected", "https://cloud.google.com:1234/foo https://cloud.google.com:443/foo https://docs.cloud.google.com:8443/x https://cloud.google.com:/foo", nil},
		{"excluded hosts and prefixes", "https://console.cloud.google.com/h https://storage.cloud.google.com/b https://docs.docs.cloud.google.com/x https://cloud.google.com.evil/d https://cloud.google.com-bad/x https://cloud.google.com@evil.com/d foohttps://cloud.google.com/d", nil},
		{"placeholders skipped", "https://cloud.google.com/{{.Path}} https://cloud.google.com/{{ .Path }} https://cloud.google.com/${var.s} https://cloud.google.com/{id} https://cloud.google.com/<language>/ref https://cloud.google.com/[PROJECT]/info https://cloud.google.com/%s https://cloud.google.com/%+v https://cloud.google.com/v%d/api https://cloud.google.com/$SERVICE https://cloud.google.com/docs/... https://cloud.google.com/foo...bar https://cloud.google.com/example https://cloud.google.com/docs/example/page", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, extractURLs(tc.line)); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestExtractDiffLinks(t *testing.T) {
	diff := `diff --git a/Bucket.yaml b/Bucket.yaml
--- a/Bucket.yaml
+++ b/Bucket.yaml
@@ -10,3 +10,4 @@
-https://cloud.google.com/removed
 https://cloud.google.com/context
+https://cloud.google.com/storage/docs#overview
+https://docs.cloud.google.com/storage/docs
diff --git a/a_test.go b/a_test.go
+++ b/a_test.go
@@ -1,0 +2,1 @@
+https://cloud.google.com/ignored-test
diff --git a/a_test.go.tmpl b/a_test.go.tmpl
+++ b/a_test.go.tmpl
@@ -1,0 +2,1 @@
+https://cloud.google.com/ignored-test-tmpl
diff --git a/vendor/p/d.go b/vendor/p/d.go
+++ b/vendor/p/d.go
@@ -1,0 +2,1 @@
+https://cloud.google.com/ignored-vendor
diff --git a/deleted.md b/deleted.md
+++ /dev/null
@@ -1,1 +0,0 @@
-https://cloud.google.com/deleted
diff --git a/docs/my file.md b/docs/my file.md
+++ b/docs/my file.md	2026-01-01
@@ -5 +5 @@
+[HTTPS://CLOUD.GOOGLE.COM/storage/docs#d](https://cloud.google.com/storage/docs)
diff --git a/docs/plus.md b/docs/plus.md
+++ b/docs/plus.md
@@ -1,1 +1,4 @@
--- /dev/null
\ No newline at end of file
+++ /dev/null
+++ https://cloud.google.com/plus-plus
+https://cloud.google.com/after-devnull
+https://cloud.google.com/plus-last
\ No newline at end of file
diff --git b/docs/rev.md a/docs/rev.md
+++ a/docs/rev.md
@@ -0,0 +1,1 @@
+https://cloud.google.com/reversed
diff --git "a/docs/q\tf.md" "b/docs/q\tf.md"
+++ "b/docs/q\tf.md"
@@ -0,0 +1,1 @@
+https://cloud.google.com/quoted
`
	got, err := extractDiffLinks(strings.NewReader(diff))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]linkLoc{
		"https://cloud.google.com/after-devnull":     {{file: "docs/plus.md", line: 3}},
		"https://cloud.google.com/plus-last":         {{file: "docs/plus.md", line: 4}},
		"https://cloud.google.com/plus-plus":         {{file: "docs/plus.md", line: 2}},
		"https://cloud.google.com/quoted":            {{file: "docs/q\tf.md", line: 1}},
		"https://cloud.google.com/reversed":          {{file: "docs/rev.md", line: 1}},
		"https://cloud.google.com/storage/docs":      {{file: "Bucket.yaml", line: 11}, {file: "docs/my file.md", line: 5}},
		"https://docs.cloud.google.com/storage/docs": {{file: "Bucket.yaml", line: 12}},
	}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(linkLoc{})); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
}

func TestCheckURL(t *testing.T) {
	// Status sequence per "METHOD /path"; once exhausted, the final status repeats.
	// GET /missing returns 200 to simulate a SPA soft-404 and must never be called.
	seqs := map[string][]int{
		"HEAD /ok": {200}, "HEAD /missing": {404}, "GET /missing": {200},
		"HEAD /no-head-405": {405}, "GET /no-head-405": {200},
		"HEAD /no-head-501": {501}, "GET /no-head-501": {404},
		"HEAD /204-to-404": {204, 204, 404}, "HEAD /always-204": {204},
		"HEAD /flaky-429": {429, 429, 200}, "HEAD /always-500": {500},
	}
	var mu sync.Mutex
	hits := map[string]int{}
	var seenUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		mu.Lock()
		seenUA = r.Header.Get("User-Agent")
		hits[key]++
		n := hits[key]
		mu.Unlock()
		if s, ok := seqs[key]; ok {
			w.WriteHeader(s[min(n-1, len(s)-1)])
			return
		}
		switch r.URL.Path {
		case "/redir-ok":
			http.Redirect(w, r, "/ok", http.StatusMovedPermanently)
		case "/redir-404":
			http.Redirect(w, r, "/missing", http.StatusMovedPermanently)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-time.After(300 * time.Millisecond):
			}
		}
	}))
	defer srv.Close()

	o := &checkCloudLinksOptions{client: srv.Client(), timeout: 40 * time.Millisecond, maxRetries: 2}
	for _, tc := range []struct {
		target     string
		wantStatus int
		wantFinal  string
		wantErr    bool
	}{
		{srv.URL + "/ok", 200, srv.URL + "/ok", false},
		{srv.URL + "/redir-ok", 200, srv.URL + "/ok", false},
		{srv.URL + "/redir-404", 404, srv.URL + "/missing", false},
		{srv.URL + "/missing", 404, srv.URL + "/missing", false},
		{srv.URL + "/no-head-405", 200, srv.URL + "/no-head-405", false},
		{srv.URL + "/no-head-501", 404, srv.URL + "/no-head-501", false},
		{srv.URL + "/204-to-404", 404, srv.URL + "/204-to-404", false},
		{srv.URL + "/always-204", 204, srv.URL + "/always-204", false},
		{srv.URL + "/flaky-429", 200, srv.URL + "/flaky-429", false},
		{srv.URL + "/always-500", 500, srv.URL + "/always-500", false},
		{srv.URL + "/loop", 0, "", true},
		{srv.URL + "/slow", 0, "", true},
	} {
		res := o.checkURL(context.Background(), tc.target)
		if res.status != tc.wantStatus || res.finalURL != tc.wantFinal || (res.err != nil) != tc.wantErr {
			t.Errorf("checkURL(%s) = %+v, want (%d, %q, err=%v)", tc.target, res, tc.wantStatus, tc.wantFinal, tc.wantErr)
		}
	}
	// Permanent request-build error must return immediately without sleeping/retrying.
	o.retryDelay = time.Hour
	if res := o.checkURL(context.Background(), "http://[::1"); res.err == nil {
		t.Error("expected error for invalid URL")
	}

	mu.Lock()
	defer mu.Unlock()
	if seenUA != cloudLinkUserAgent {
		t.Errorf("User-Agent = %q, want %q", seenUA, cloudLinkUserAgent)
	}
	wantHits := map[string]int{
		"HEAD /missing": 2, "GET /missing": 0, "GET /no-head-405": 1, "HEAD /no-head-501": 1,
		"HEAD /204-to-404": 3, "HEAD /always-204": 3, "HEAD /flaky-429": 3, "HEAD /always-500": 3,
	}
	for k, want := range wantHits {
		if hits[k] != want {
			t.Errorf("hits[%q] = %d, want %d", k, hits[k], want)
		}
	}
	if hits["HEAD /loop"] > 11 {
		t.Errorf("hits[HEAD /loop] = %d, want <= 11 (no retries on redirect loop)", hits["HEAD /loop"])
	}
}

func TestFormatAndEndToEnd(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	results := []linkResult{
		{url: "https://cloud.google.com/ok", status: 200, locs: []linkLoc{{file: "a.md", line: 1}}},
		{url: "https://cloud.google.com/gone", finalURL: "https://docs.cloud.google.com/gone", status: 404, locs: []linkLoc{{file: "a.md", line: 10}, {file: "b.md"}}},
		{url: "https://cloud.google.com/empty", status: 204, locs: []linkLoc{{file: "c.md", line: 2}}},
		{url: "https://cloud.google.com/net%20err", err: errors.New("timeout\nretry"), locs: []linkLoc{{file: "d.md", line: 4}}},
	}
	var local, gha bytes.Buffer
	b, bo, w := formatCloudLinkResults(&local, results, false)
	if b != 1 || bo != 2 || w != 2 {
		t.Fatalf("counts = (%d,%d,%d), want (1,2,2)", b, bo, w)
	}
	formatCloudLinkResults(&gha, results, true)
	for _, tc := range []struct{ got, want string }{
		{local.String(), "ERROR a.md:10: broken cloud link (HTTP 404): https://cloud.google.com/gone (redirected to https://docs.cloud.google.com/gone)\n"},
		{local.String(), "ERROR b.md: broken cloud link (HTTP 404): https://cloud.google.com/gone (redirected to https://docs.cloud.google.com/gone)\n"},
		{local.String(), "WARNING c.md:2: cloud link returned HTTP 204: https://cloud.google.com/empty\n"},
		{gha.String(), "::error file=a.md,line=10::broken cloud link (HTTP 404): https://cloud.google.com/gone (redirected to https://docs.cloud.google.com/gone)\n"},
		{gha.String(), "::error file=b.md::broken cloud link (HTTP 404): https://cloud.google.com/gone (redirected to https://docs.cloud.google.com/gone)\n"},
		{gha.String(), "::warning file=d.md,line=4::could not verify cloud link https://cloud.google.com/net%2520err: timeoutretry\n"},
	} {
		if !strings.Contains(tc.got, tc.want) {
			t.Errorf("missing %q in:\n%s", tc.want, tc.got)
		}
	}

	var mu sync.Mutex
	okHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			mu.Lock()
			okHits++
			mu.Unlock()
		case "/warn":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	target, _ := url.Parse(srv.URL)

	repo, runGit, write := initTestGitRepo(t)
	write("docs/existing.md", "https://cloud.google.com/missing\n")
	runGit("add", ".")
	runGit("commit", "-m", "initial")
	write("docs/ok.md", "https://cloud.google.com/ok\nhttps://cloud.google.com/ok\nhttps://cloud.google.com/warn\n")
	write("mmv1/products/storage/Bucket.yaml", "description: https://cloud.google.com/warn\n")
	write("README.md", "https://cloud.google.com/ok\n")
	write("mmv1/third_party/terraform/services/foo/foo_test.go", "// https://cloud.google.com/missing\n")
	write("mmv1/third_party/terraform/services/foo/foo_test.go.tmpl", "// https://cloud.google.com/missing\n")
	write("mmv1/vendor/p/d.go", "// https://cloud.google.com/missing\n")
	write("mmv1/untracked-binary", "https://cloud.google.com/missing\n")
	write("tmp/ignored.md", "https://cloud.google.com/missing\n")

	var stdout, stderr bytes.Buffer
	opts := &checkCloudLinksOptions{
		stdout: &stdout, stderr: &stderr, timeout: time.Second,
		client: &http.Client{Transport: &rewriteHostTransport{target: target, base: srv.Client().Transport}},
		diff:   diffFlags{gitFlags: gitFlags{repoDir: repo, baseRef: "main", includeUntracked: true}},
	}
	if err := opts.run(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v\nstderr:\n%s", err, stderr.String())
	}
	if okHits != 1 || !strings.Contains(stderr.String(), "WARNING docs/ok.md:3:") || !strings.Contains(stderr.String(), "WARNING mmv1/products/storage/Bucket.yaml:1:") || !strings.Contains(stdout.String(), "2 unique") {
		t.Errorf("okHits=%d stdout=%q stderr=%q", okHits, stdout.String(), stderr.String())
	}
	write("docs/bad.md", "https://cloud.google.com/missing\n")
	stderr.Reset()
	if err := opts.run(context.Background()); err == nil || !strings.Contains(stderr.String(), "ERROR docs/bad.md:1:") || strings.Contains(stderr.String(), "existing.md") {
		t.Errorf("expected 404 for docs/bad.md only, err=%v stderr=%q", err, stderr.String())
	}
	if err := os.Remove(filepath.Join(repo, "docs/bad.md")); err != nil {
		t.Fatal(err)
	}
	write("README.md", "https://cloud.google.com/missing\n")
	stderr.Reset()
	if err := opts.run(context.Background()); err == nil || !strings.Contains(stderr.String(), "ERROR README.md:1:") {
		t.Errorf("expected 404 for root README.md, err=%v stderr=%q", err, stderr.String())
	}
}

func TestHardening(t *testing.T) {
	t.Run("redirect policy", func(t *testing.T) {
		for _, tc := range []struct {
			raw  string
			hops int
			want error
		}{
			{"https://docs.cloud.google.com/x", 1, nil},
			{"https://cloud.google.com:443/x", 4, nil},
			{"http://cloud.google.com/x", 1, errDisallowedRedirect},
			{"https://cloud.google.com:8443/x", 1, errDisallowedRedirect},
			{"https://127.0.0.1/x", 1, errDisallowedRedirect},
			{"https://evil.example/x", 1, errDisallowedRedirect},
			{"https://user@cloud.google.com/x", 1, errDisallowedRedirect},
			{"https://docs.cloud.google.com/x", 5, errTooManyRedirects},
		} {
			req, _ := http.NewRequest(http.MethodHead, tc.raw, nil)
			if got := checkCloudRedirect(req, make([]*http.Request, tc.hops)); !errors.Is(got, tc.want) {
				t.Errorf("checkCloudRedirect(%q, %d) = %v, want %v", tc.raw, tc.hops, got, tc.want)
			}
		}

		var evilHits, loopHits, okDocs atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/redir-evil":
				evilHits.Add(1)
				http.Redirect(w, r, "https://evil.example/secret-tok", http.StatusFound)
			case "/redir-docs":
				http.Redirect(w, r, "https://docs.cloud.google.com/ok?tok=1#frag", http.StatusMovedPermanently)
			case "/loop":
				loopHits.Add(1)
				http.Redirect(w, r, "https://cloud.google.com/loop", http.StatusFound)
			case "/ok":
				if r.Host == "docs.cloud.google.com" {
					okDocs.Add(1)
				}
				w.WriteHeader(http.StatusOK)
			default:
				t.Errorf("unexpected request %s %s", r.Host, r.URL.String())
			}
		}))
		defer srv.Close()
		target, _ := url.Parse(srv.URL)
		o := &checkCloudLinksOptions{
			client:     &http.Client{CheckRedirect: checkCloudRedirect, Transport: &rewriteHostTransport{target: target, base: srv.Client().Transport}},
			timeout:    time.Second,
			maxRetries: 2,
			retryDelay: time.Hour,
		}
		res := o.checkURL(context.Background(), "https://cloud.google.com/redir-evil")
		if !errors.Is(res.err, errDisallowedRedirect) || evilHits.Load() != 1 {
			t.Fatalf("redir-evil: res=%+v hits=%d", res, evilHits.Load())
		}
		res.locs = []linkLoc{{file: "a.md", line: 1}}
		var out bytes.Buffer
		formatCloudLinkResults(&out, []linkResult{res}, false)
		if !strings.Contains(out.String(), errDisallowedRedirect.Error()) || strings.Contains(out.String(), "evil.example") || strings.Contains(out.String(), "secret-tok") {
			t.Errorf("disallowed redirect leaked target or wrong msg: %q", out.String())
		}
		okRes := o.checkURL(context.Background(), "https://cloud.google.com/redir-docs")
		if okRes.err != nil || okRes.status != 200 || okDocs.Load() != 1 || okRes.finalURL != srv.URL+"/ok" {
			t.Errorf("redir-docs: %+v okDocs=%d", okRes, okDocs.Load())
		}
		loopRes := o.checkURL(context.Background(), "https://cloud.google.com/loop")
		if !errors.Is(loopRes.err, errTooManyRedirects) || loopHits.Load() != cloudLinkMaxRedirects {
			t.Errorf("loop: res=%+v hits=%d", loopRes, loopHits.Load())
		}
	})

	t.Run("sanitize and gha escaping", func(t *testing.T) {
		long := strings.Repeat("é", 300) // 600 bytes UTF-8
		got := sanitize(long)
		if len(got) > 512 || !strings.HasSuffix(got, "...") || !utf8.ValidString(got) {
			t.Errorf("sanitize truncation invalid: len=%d valid=%v", len(got), utf8.ValidString(got))
		}
		res := []linkResult{{
			url:      "https://cloud.google.com/a\u009bb",
			finalURL: "https://docs.cloud.google.com/c\u202ed",
			err:      errors.New("bad\x1b[31m\x7f\u0085\r\nline"),
			locs:     []linkLoc{{file: "a:b,c%1\x1b\n::error::FAKE", line: 2}},
		}}
		var local, gha bytes.Buffer
		formatCloudLinkResults(&local, res, false)
		formatCloudLinkResults(&gha, res, true)
		for _, s := range []string{local.String(), gha.String()} {
			body := strings.TrimSuffix(s, "\n")
			if strings.ContainsAny(body, "\x1b\r\n\x7f\u0085\u009b\u202e") {
				t.Errorf("control/bidi char leaked in %q", s)
			}
		}
		if !strings.HasPrefix(gha.String(), "::warning file=a%3Ab%2Cc%251%3A%3Aerror%3A%3AFAKE,line=2::") {
			t.Errorf("GHA file= not escaped properly: %q", gha.String())
		}
	})

	t.Run("url cap and cancellation", func(t *testing.T) {
		var diff strings.Builder
		diff.WriteString("diff --git a/d.md b/d.md\n+++ b/d.md\n@@ -0,0 +1,205 @@\n")
		for i := range 205 {
			fmt.Fprintf(&diff, "+https://cloud.google.com/p/%03d\n", i)
		}
		diffPath := filepath.Join(t.TempDir(), "many.diff")
		if err := os.WriteFile(diffPath, []byte(diff.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
		}))
		defer srv.Close()
		target, _ := url.Parse(srv.URL)
		var stdout, stderr bytes.Buffer
		o := &checkCloudLinksOptions{
			stdout: &stdout, stderr: &stderr, timeout: time.Second,
			client: &http.Client{Transport: &rewriteHostTransport{target: target, base: srv.Client().Transport}},
			diff:   diffFlags{diffFile: diffPath},
		}
		if err := o.run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if calls.Load() != cloudLinkMaxURLs || !strings.Contains(stderr.String(), "205") {
			t.Errorf("calls=%d stdout=%q stderr=%q", calls.Load(), stdout.String(), stderr.String())
		}

		ctx, cancel := context.WithCancel(context.Background())
		var retryHits atomic.Int32
		o2 := &checkCloudLinksOptions{
			client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				retryHits.Add(1)
				cancel()
				return &http.Response{StatusCode: http.StatusInternalServerError, Body: http.NoBody}, nil
			})},
			timeout: time.Second, maxRetries: 2, retryDelay: time.Hour,
		}
		if res := o2.checkURL(ctx, "https://cloud.google.com/x"); res.status != 500 || retryHits.Load() != 1 {
			t.Errorf("canceled retry: res=%+v hits=%d", res, retryHits.Load())
		}
		if res := o2.checkURL(ctx, "https://cloud.google.com/y"); !errors.Is(res.err, context.Canceled) || retryHits.Load() != 1 {
			t.Errorf("pre-canceled call: res=%+v hits=%d", res, retryHits.Load())
		}
	})

	t.Run("quoted special filenames cannot hide 404", func(t *testing.T) {
		diff := strings.Join([]string{
			`diff --git "a/foo_test.go\t.md" "b/foo_test.go\t.md"`,
			`--- /dev/null`,
			`+++ "b/foo_test.go\t.md"`,
			`@@ -0,0 +1,1 @@`,
			`+https://cloud.google.com/miss-tab`,
			`diff --git "a/foo_test.go.tmpl\t.md" "b/foo_test.go.tmpl\t.md"`,
			`--- /dev/null`,
			`+++ "b/foo_test.go.tmpl\t.md"`,
			`@@ -0,0 +1,1 @@`,
			`+https://cloud.google.com/miss-tmpl-tab`,
			`diff --git "a/y\n+++ /dev/null" "b/y\n+++ /dev/null"`,
			`--- /dev/null`,
			`+++ "b/y\n+++ /dev/null"`,
			`@@ -0,0 +1,1 @@`,
			`+https://cloud.google.com/miss-nl`,
		}, "\n") + "\n"
		refs, err := extractDiffLinks(strings.NewReader(diff))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ url, file string }{
			{"https://cloud.google.com/miss-tab", "foo_test.go\t.md"},
			{"https://cloud.google.com/miss-tmpl-tab", "foo_test.go.tmpl\t.md"},
			{"https://cloud.google.com/miss-nl", "y\n+++ /dev/null"},
		} {
			if len(refs[tc.url]) != 1 || refs[tc.url][0].file != tc.file {
				t.Errorf("refs[%s] = %+v, want file %q", tc.url, refs[tc.url], tc.file)
			}
		}
	})
}
