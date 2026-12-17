package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

const (
	// Custom User-Agent: cloud.google.com returns HTTP 200 to Go's default
	// Go-http-client/1.1 even for nonexistent pages.
	cloudLinkUserAgent    = "magic-modules-link-check/1.0 (+https://github.com/GoogleCloudPlatform/magic-modules)"
	cloudLinkConcurrency  = 8
	cloudLinkTimeout      = 15 * time.Second
	cloudLinkTotalTimeout = 2 * time.Minute
	cloudLinkMaxRetries   = 2
	cloudLinkRetryDelay   = 500 * time.Millisecond
	cloudLinkMaxDrain     = 64 * 1024
	cloudLinkMaxURLs      = 200
	cloudLinkMaxRedirects = 5

	checkCloudLinksShort = "Check added cloud.google.com links in a diff for HTTP 404s."
	checkCloudLinksLong  = `Check added http(s) links on cloud.google.com and docs.cloud.google.com in a
unified diff (skips explicit ports, other subdomains, *_test.go,
*_test.go.tmpl, vendor/, and placeholders; upgrades http to https, strips
queries, and caps at 200 URLs). In git-diff mode, scopes checks to repository
source and doc files. Follows https redirects within those two hosts, retries
transient 204/429/5xx (except 501) and network errors, and fails only on final
HTTP 404; others warn.

Examples:
  template-check check-cloud-links --base-ref upstream/main --include-untracked
  git diff -U0 upstream/main...HEAD | template-check check-cloud-links --diff-file -`
)

var (
	hunkHeaderRe = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)
	// Keep <, >, {, } so templates/placeholders stay intact for filtering.
	cloudURLRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(https?://(?:docs\.)?cloud\.google\.com(?:[/?#][^\s"'` + "`" + `\]|\\]*)?)`)
	hostContRe = regexp.MustCompile(`^(?:[A-Za-z0-9@:-]|\.[A-Za-z0-9])`)
	// Matches $VAR and printf verbs (%s, %+v, %d, ...) without flagging %XX hex escapes.
	placeholderRe         = regexp.MustCompile(`\$[A-Za-z_][A-Za-z0-9_]*|%(?:[+#\- ]*[svqTxX]|[+#\- ]+[df]|[df](?:[^0-9A-Fa-f]|$))`)
	ghaEscaper            = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	ghaPropEscaper        = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
	errDisallowedRedirect = errors.New("redirect to disallowed host/scheme skipped")
	errTooManyRedirects   = errors.New("stopped after too many redirects")

	// Scope git diff and --include-untracked to source/doc paths so unrelated
	// untracked scratch files, logs, or built binaries are not scanned or
	// rejected by git_diff size limits.
	cloudLinkPathspecs = buildCloudLinkPathspecs(
		[]string{"mmv1", "docs", ".agents", "tools", ".ci", ".github", "scripts"},
		[]string{"*.yaml", "*.yml", "*.md", "*.markdown", "*.tmpl", "*.go", "*.sh", "*.py"},
	)
)

func buildCloudLinkPathspecs(dirs, exts []string) []string {
	specs := make([]string, 0, len(dirs)*len(exts)+5)
	for _, d := range dirs {
		for _, e := range exts {
			specs = append(specs, d+"/"+e)
		}
	}
	return append(specs,
		":(top,glob)*.md",
		":(exclude)vendor/*",
		":(exclude)*/vendor/*",
		":(exclude)*_test.go",
		":(exclude)*_test.go.tmpl",
	)
}

type linkLoc struct {
	file string
	line int
}

type linkResult struct {
	url, finalURL string
	status        int
	err           error
	locs          []linkLoc
}

type checkCloudLinksOptions struct {
	stdout, stderr io.Writer
	diff           diffFlags
	client         *http.Client
	timeout        time.Duration
	maxRetries     int
	retryDelay     time.Duration
}

func newCheckCloudLinksCmd(_ *rootOptions) *cobra.Command {
	o := &checkCloudLinksOptions{
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		client:     &http.Client{CheckRedirect: checkCloudRedirect},
		timeout:    cloudLinkTimeout,
		maxRetries: cloudLinkMaxRetries,
		retryDelay: cloudLinkRetryDelay,
	}
	cmd := &cobra.Command{
		Use:   "check-cloud-links",
		Short: checkCloudLinksShort,
		Long:  checkCloudLinksLong,
		RunE:  func(c *cobra.Command, _ []string) error { return o.run(c.Context()) },
	}
	o.diff.bind(cmd)
	return cmd
}

func (o *checkCloudLinksOptions) run(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	r, closeDiff, err := o.diff.open(0, cloudLinkPathspecs)
	if err != nil {
		return err
	}
	defer closeDiff()

	refs, err := extractDiffLinks(r)
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		fmt.Fprintln(o.stdout, "No added cloud.google.com links found.")
		return nil
	}

	urls := slices.Sorted(maps.Keys(refs))
	if len(urls) > cloudLinkMaxURLs {
		fmt.Fprintf(o.stderr, "WARNING: found %d unique cloud.google.com links; checking only the first %d.\n", len(urls), cloudLinkMaxURLs)
		urls = urls[:cloudLinkMaxURLs]
	}
	ctx, cancel := context.WithTimeout(ctx, cloudLinkTotalTimeout)
	defer cancel()
	results := make([]linkResult, len(urls))
	sem := make(chan struct{}, cloudLinkConcurrency)
	var wg sync.WaitGroup
	for i, u := range urls {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			res := o.checkURL(ctx, u)
			res.locs = refs[u]
			results[i] = res
		})
	}
	wg.Wait()

	broken, brokenOccs, warnings := formatCloudLinkResults(o.stderr, results, os.Getenv("GITHUB_ACTIONS") == "true")
	fmt.Fprintf(o.stdout, "Checked %d unique cloud.google.com link(s): %d broken (404), %d warning(s).\n", len(urls), broken, warnings)
	if broken > 0 {
		return fmt.Errorf("found %d broken cloud.google.com link(s) returning HTTP 404 (%d occurrence(s))", broken, brokenOccs)
	}
	return nil
}

func extractDiffLinks(r io.Reader) (map[string][]linkLoc, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 10*1024*1024)

	refs := make(map[string][]linkLoc)
	file, prefix := "", "b/"
	var oldRem, newRem, lineNo int

	for sc.Scan() {
		line := sc.Text()
		if rest, ok := strings.CutPrefix(line, "diff --git "); ok {
			file, prefix, oldRem, newRem, lineNo = "", "b/", 0, 0, 0
			if strings.HasPrefix(strings.TrimPrefix(rest, `"`), "b/") {
				prefix = "a/" // reversed diff (git diff -R)
			}
			continue
		}
		// Only parse --- / +++ / @@ outside a hunk so added "++ " lines aren't misread.
		if oldRem == 0 && newRem == 0 {
			if rest, ok := strings.CutPrefix(line, "+++ "); ok {
				target, _, _ := strings.Cut(rest, "\t")
				file = ""
				if target != "/dev/null" {
					if strings.HasPrefix(target, `"`) {
						if u, err := strconv.Unquote(target); err == nil {
							target = u
						}
					}
					file = strings.TrimPrefix(target, prefix)
				}
				continue
			}
			if strings.HasPrefix(line, "--- ") {
				continue
			}
			if m := hunkHeaderRe.FindStringSubmatch(line); m != nil {
				oldRem, newRem = hunkCount(m[1]), hunkCount(m[3])
				lineNo, _ = strconv.Atoi(m[2])
				continue
			}
		}
		if len(line) == 0 || strings.HasPrefix(line, `\ `) {
			continue
		}
		switch line[0] {
		case '+':
			newRem = max(0, newRem-1)
			loc := linkLoc{file, lineNo}
			if lineNo > 0 {
				lineNo++
			}
			clean := path.Clean(strings.ReplaceAll(file, `\`, "/"))
			if file == "" || strings.HasPrefix(clean, "vendor/") || strings.Contains(clean, "/vendor/") || strings.HasSuffix(clean, "_test.go") || strings.HasSuffix(clean, "_test.go.tmpl") {
				continue
			}
			for _, u := range extractURLs(line[1:]) {
				if locs := refs[u]; len(locs) == 0 || locs[len(locs)-1] != loc {
					refs[u] = append(locs, loc)
				}
			}
		case '-':
			oldRem = max(0, oldRem-1)
		case ' ':
			oldRem, newRem = max(0, oldRem-1), max(0, newRem-1)
			if lineNo > 0 {
				lineNo++
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("error reading diff: %w", err)
	}
	return refs, nil
}

func hunkCount(s string) int {
	if s == "" {
		return 1
	}
	n, _ := strconv.Atoi(s)
	return n
}

func extractURLs(line string) []string {
	var out []string
	for _, idx := range cloudURLRe.FindAllStringSubmatchIndex(line, -1) {
		raw := line[idx[2]:idx[3]]
		if _, after, _ := strings.Cut(raw, "://"); !strings.ContainsAny(after, "/?#") && hostContRe.MatchString(line[idx[3]:]) {
			continue
		}
		// Truncate at first unmatched ), >, or } while keeping balanced pairs intact.
		var depth [3]int
		for i := range len(raw) {
			if j := strings.IndexByte("(<{", raw[i]); j >= 0 {
				depth[j]++
			} else if j := strings.IndexByte(")>}", raw[i]); j >= 0 {
				if depth[j] == 0 {
					raw = raw[:i]
					break
				}
				depth[j]--
			}
		}
		if strings.Contains(raw, "...") {
			continue
		}
		raw, _, _ = strings.Cut(strings.TrimRight(raw, ".,;:'\"`]!?"), "#")
		if raw == "" || strings.ContainsAny(raw, "{}<>[]") || placeholderRe.MatchString(raw) {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || u.Port() != "" || !isAllowedCloudHost(u.Host) {
			continue
		}
		u.Scheme, u.Host, u.RawQuery, u.ForceQuery = "https", strings.ToLower(u.Host), "", false
		if slices.ContainsFunc(strings.Split(u.Path, "/"), func(s string) bool { return strings.EqualFold(s, "example") }) {
			continue
		}
		out = append(out, u.String())
	}
	return out
}

// checkURL sends HEAD and falls back to GET only on 405/501. It must not fall
// back on 404 because cloud.google.com returns an HTTP 200 SPA soft-404 shell
// to GET for custom User-Agents while HEAD returns 404.
func (o *checkCloudLinksOptions) checkURL(ctx context.Context, rawURL string) linkResult {
	res := o.probe(ctx, http.MethodHead, rawURL)
	if res.err == nil && (res.status == http.StatusMethodNotAllowed || res.status == http.StatusNotImplemented) {
		return o.probe(ctx, http.MethodGet, rawURL)
	}
	return res
}

func (o *checkCloudLinksOptions) probe(ctx context.Context, method, rawURL string) linkResult {
	if err := ctx.Err(); err != nil {
		return linkResult{url: rawURL, err: err}
	}
	var res linkResult
	for attempt := range o.maxRetries + 1 {
		reqCtx, cancel := context.WithTimeout(ctx, o.timeout)
		req, err := http.NewRequestWithContext(reqCtx, method, rawURL, nil)
		if err != nil {
			cancel()
			return linkResult{url: rawURL, err: fmt.Errorf("build request: %w", err)}
		}
		req.Header.Set("User-Agent", cloudLinkUserAgent)
		resp, err := o.client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, cloudLinkMaxDrain))
			_ = resp.Body.Close()
		}
		cancel()

		if err != nil {
			res = linkResult{url: rawURL, err: err}
			var ue *url.Error
			perm := errors.Is(err, errDisallowedRedirect) || errors.Is(err, errTooManyRedirects) || (errors.As(err, &ue) && ue.Err != nil && !ue.Timeout() && strings.Contains(ue.Err.Error(), "stopped after"))
			if perm || ctx.Err() != nil || attempt == o.maxRetries {
				return res
			}
		} else {
			res = linkResult{url: rawURL, status: resp.StatusCode}
			if resp.Request != nil && resp.Request.URL != nil {
				fu := *resp.Request.URL
				fu.RawQuery, fu.ForceQuery, fu.Fragment = "", false, ""
				res.finalURL = fu.String()
			}
			s := resp.StatusCode
			retryable := s == http.StatusNoContent || s == http.StatusTooManyRequests || (s >= 500 && s != http.StatusNotImplemented)
			if !retryable || ctx.Err() != nil || attempt == o.maxRetries {
				return res
			}
		}
		if d := min(o.retryDelay<<attempt, 10*time.Second); d > 0 {
			t := time.NewTimer(d)
			select {
			case <-ctx.Done():
				t.Stop()
				return res
			case <-t.C:
			}
		}
	}
	return res
}

func formatCloudLinkResults(w io.Writer, results []linkResult, githubActions bool) (broken, brokenOccs, warnings int) {
	for _, r := range results {
		var level, msg string
		switch {
		case r.err == nil && r.status == http.StatusNotFound:
			level, msg = "error", fmt.Sprintf("broken cloud link (HTTP 404): %s", r.url)
			broken++
			brokenOccs += len(r.locs)
		case r.err != nil:
			detail := r.err
			if errors.Is(r.err, errDisallowedRedirect) {
				detail = errDisallowedRedirect
			} else if errors.Is(r.err, errTooManyRedirects) {
				detail = errTooManyRedirects
			}
			level, msg = "warning", fmt.Sprintf("could not verify cloud link %s: %v", r.url, detail)
			warnings++
		case r.status == http.StatusNoContent || r.status >= 400:
			level, msg = "warning", fmt.Sprintf("cloud link returned HTTP %d: %s", r.status, r.url)
			warnings++
		default:
			continue
		}
		if r.finalURL != "" && r.finalURL != r.url {
			msg += fmt.Sprintf(" (redirected to %s)", r.finalURL)
		}
		msg = sanitize(msg)
		for _, loc := range r.locs {
			file := sanitize(loc.file)
			if githubActions {
				attr := ""
				if loc.line > 0 {
					attr = fmt.Sprintf(",line=%d", loc.line)
				}
				fmt.Fprintf(w, "::%s file=%s%s::%s\n", level, ghaPropEscaper.Replace(file), attr, ghaEscaper.Replace(msg))
				continue
			}
			suffix := ""
			if loc.line > 0 {
				suffix = fmt.Sprintf(":%d", loc.line)
			}
			fmt.Fprintf(w, "%s %s%s: %s\n", strings.ToUpper(level), file, suffix, msg)
		}
	}
	return broken, brokenOccs, warnings
}

func isAllowedCloudHost(host string) bool {
	return strings.EqualFold(host, "cloud.google.com") || strings.EqualFold(host, "docs.cloud.google.com")
}

func checkCloudRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= cloudLinkMaxRedirects {
		return errTooManyRedirects
	}
	u := req.URL
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") || !isAllowedCloudHost(u.Hostname()) {
		return errDisallowedRedirect
	}
	return nil
}

func sanitize(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	if len(s) <= 512 {
		return s
	}
	n := 509
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "..."
}
