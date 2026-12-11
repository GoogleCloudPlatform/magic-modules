package dns

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	"google.golang.org/api/dns/v1"
)

func makeTestRRSet(name, rType string, rrdatas ...string) *dns.ResourceRecordSet {
	return &dns.ResourceRecordSet{
		Name:    name,
		Type:    rType,
		Ttl:     300,
		Rrdatas: rrdatas,
	}
}

func TestCombineDnsChanges_doesNotMutateInputs(t *testing.T) {
	chg1 := &dns.Change{
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("a.example.com.", "A", "1.1.1.1")},
	}
	chg2 := &dns.Change{
		Deletions: []*dns.ResourceRecordSet{makeTestRRSet("b.example.com.", "A", "2.2.2.2")},
	}
	chg3 := &dns.Change{
		Deletions: []*dns.ResourceRecordSet{makeTestRRSet("c.example.com.", "A", "3.3.3.3")},
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("c.example.com.", "A", "3.3.3.4")},
	}

	b1 := newDnsChangeBatch(chg1)
	b2 := newDnsChangeBatch(chg2)
	b3 := newDnsChangeBatch(chg3)

	combinedRaw, err := combineDnsChanges(b1, b2)
	if err != nil {
		t.Fatalf("unexpected error combining b1+b2: %v", err)
	}
	combinedRaw, err = combineDnsChanges(combinedRaw, b3)
	if err != nil {
		t.Fatalf("unexpected error combining (b1+b2)+b3: %v", err)
	}

	combined := combinedRaw.(*dnsChangeBatch)
	if len(combined.change.Additions) != 2 {
		t.Fatalf("expected 2 additions, got %d", len(combined.change.Additions))
	}
	if len(combined.change.Deletions) != 2 {
		t.Fatalf("expected 2 deletions, got %d", len(combined.change.Deletions))
	}

	// Verify original single requests were never mutated.
	if len(chg1.Additions) != 1 || len(chg1.Deletions) != 0 {
		t.Errorf("chg1 was mutated: %+v", chg1)
	}
	if len(chg2.Additions) != 0 || len(chg2.Deletions) != 1 {
		t.Errorf("chg2 was mutated: %+v", chg2)
	}
	if len(chg3.Additions) != 1 || len(chg3.Deletions) != 1 {
		t.Errorf("chg3 was mutated: %+v", chg3)
	}
	if len(b1.keys) != 1 || len(b2.keys) != 1 || len(b3.keys) != 1 {
		t.Errorf("original batch key maps were mutated: %d, %d, %d", len(b1.keys), len(b2.keys), len(b3.keys))
	}
}

func TestCanCombineDnsChanges_limits(t *testing.T) {
	// Build a batch with exactly 1,000 additions and 1,000 deletions.
	additions := make([]*dns.ResourceRecordSet, maxDnsChangeAdditions)
	deletions := make([]*dns.ResourceRecordSet, maxDnsChangeDeletions)
	for i := 0; i < maxDnsChangeAdditions; i++ {
		additions[i] = makeTestRRSet(fmt.Sprintf("add-%d.example.com.", i), "A", "1.1.1.1")
		deletions[i] = makeTestRRSet(fmt.Sprintf("del-%d.example.com.", i), "A", "2.2.2.2")
	}

	// 999 additions + 1 addition => true
	batch999Add := newDnsChangeBatch(&dns.Change{Additions: additions[:maxDnsChangeAdditions-1]})
	oneAdd := newDnsChangeBatch(&dns.Change{Additions: additions[maxDnsChangeAdditions-1:]})
	if !canCombineDnsChanges(batch999Add, oneAdd) {
		t.Fatalf("expected 999 + 1 additions to be combinable")
	}

	// 1,000 additions + 1 addition => false
	batch1000Add := newDnsChangeBatch(&dns.Change{Additions: additions})
	extraAdd := newDnsChangeBatch(&dns.Change{Additions: []*dns.ResourceRecordSet{makeTestRRSet("extra.example.com.", "A", "1.1.1.1")}})
	if canCombineDnsChanges(batch1000Add, extraAdd) {
		t.Fatalf("expected 1000 + 1 additions NOT to be combinable")
	}

	// 1,000 additions + 1,000 deletions => true (limits are independent!)
	batch1000Del := newDnsChangeBatch(&dns.Change{Deletions: deletions})
	if !canCombineDnsChanges(batch1000Add, batch1000Del) {
		t.Fatalf("expected 1000 additions + 1000 deletions to be combinable")
	}

	// 1,000 deletions + 1 deletion => false
	extraDel := newDnsChangeBatch(&dns.Change{Deletions: []*dns.ResourceRecordSet{makeTestRRSet("extra-del.example.com.", "A", "2.2.2.2")}})
	if canCombineDnsChanges(batch1000Del, extraDel) {
		t.Fatalf("expected 1000 + 1 deletions NOT to be combinable")
	}
}

func TestCanCombineDnsChanges_rrdataSizeLimit(t *testing.T) {
	bigData := strings.Repeat("a", 60000)
	b1 := newDnsChangeBatch(&dns.Change{
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("big1.example.com.", "TXT", bigData)},
	})
	b2 := newDnsChangeBatch(&dns.Change{
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("big2.example.com.", "TXT", bigData)},
	})
	small := newDnsChangeBatch(&dns.Change{
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("small.example.com.", "TXT", strings.Repeat("b", 40000))},
	})

	if !canCombineDnsChanges(b1, small) {
		t.Fatalf("expected 60000 + 40000 <= 100000 bytes to be combinable")
	}
	if canCombineDnsChanges(b1, b2) {
		t.Fatalf("expected 60000 + 60000 > 100000 bytes NOT to be combinable")
	}
}

func TestCanCombineDnsChanges_conflictingRecordKeys(t *testing.T) {
	addA := newDnsChangeBatch(&dns.Change{
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("foo.example.com.", "A", "1.1.1.1")},
	})
	addAUpper := newDnsChangeBatch(&dns.Change{
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("FOO.example.com.", "a", "1.1.1.2")},
	})
	delA := newDnsChangeBatch(&dns.Change{
		Deletions: []*dns.ResourceRecordSet{makeTestRRSet("foo.example.com.", "A", "1.1.1.1")},
	})
	addCNAME := newDnsChangeBatch(&dns.Change{
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("foo.example.com.", "CNAME", "bar.example.com.")},
	})

	if canCombineDnsChanges(addA, addAUpper) {
		t.Errorf("expected duplicate (name, type) additions NOT to be combinable")
	}
	if canCombineDnsChanges(addA, delA) {
		t.Errorf("expected conflicting add+delete on same (name, type) NOT to be combinable")
	}
	if !canCombineDnsChanges(delA, addCNAME) {
		t.Errorf("expected different types (delete A + add CNAME) on same name to be combinable")
	}
}

func TestSortResourceRecordSets_deterministic(t *testing.T) {
	r1 := makeTestRRSet("a.example.com.", "A", "1.1.1.1")
	r2 := makeTestRRSet("b.example.com.", "A", "2.2.2.2")
	r3 := makeTestRRSet("b.example.com.", "AAAA", "::1")

	s1 := sortResourceRecordSets([]*dns.ResourceRecordSet{r3, r1, r2})
	s2 := sortResourceRecordSets([]*dns.ResourceRecordSet{r2, r3, r1})

	for i := range s1 {
		if s1[i].Name != s2[i].Name || s1[i].Type != s2[i].Type {
			t.Fatalf("expected identical sorted order at index %d: got (%s,%s) vs (%s,%s)",
				i, s1[i].Name, s1[i].Type, s2[i].Name, s2[i].Type)
		}
	}
}

func newMockDnsConfig(t *testing.T, serverURL string, batchCfg *transport_tpg.BatchingConfig) (*transport_tpg.Config, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cfg := &transport_tpg.Config{
		Client:    &http.Client{},
		Context:   ctx,
		UserAgent: "test-agent",
		SleepUnit: time.Millisecond,
		CustomEndpoints: map[string]string{
			Product.CustomEndpointField: serverURL + "/dns/v1/",
		},
		BatchingConfig:    batchCfg,
		RequestBatcherDns: transport_tpg.NewRequestBatcher("DNS-test", ctx, batchCfg),
	}
	return cfg, cancel
}

func TestBatchRequestDnsChange_largeScaleChunkingAndSharedWait(t *testing.T) {
	var createCalls int64
	var getCalls int64
	var mu sync.Mutex
	var maxAdditionsSeen int
	var maxDeletionsSeen int
	var totalAdditionsSeen int
	var totalDeletionsSeen int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/changes") {
			var chg dns.Change
			if err := json.NewDecoder(r.Body).Decode(&chg); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			id := atomic.AddInt64(&createCalls, 1)
			mu.Lock()
			if len(chg.Additions) > maxAdditionsSeen {
				maxAdditionsSeen = len(chg.Additions)
			}
			if len(chg.Deletions) > maxDeletionsSeen {
				maxDeletionsSeen = len(chg.Deletions)
			}
			totalAdditionsSeen += len(chg.Additions)
			totalDeletionsSeen += len(chg.Deletions)
			mu.Unlock()

			chg.Id = fmt.Sprintf("%d", id)
			chg.Status = "pending"
			_ = json.NewEncoder(w).Encode(&chg)
			return
		}
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/changes/") {
			atomic.AddInt64(&getCalls, 1)
			_ = json.NewEncoder(w).Encode(&dns.Change{
				Id:     "1",
				Status: "done",
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	cfg, cancel := newMockDnsConfig(t, server.URL, &transport_tpg.BatchingConfig{
		SendAfter:      200 * time.Millisecond,
		EnableBatching: true,
	})
	defer cancel()

	// Fire 2,500 concurrent additions + 1,500 concurrent deletions in the same zone.
	// With 1,000 additions and 1,000 deletions per change, at least 3 API calls are needed
	// (and far fewer than 4,000!).
	const numAdds = 2500
	const numDels = 1500
	var wg sync.WaitGroup
	errCh := make(chan error, numAdds+numDels)

	for i := 0; i < numAdds; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			chg := &dns.Change{
				Additions: []*dns.ResourceRecordSet{
					makeTestRRSet(fmt.Sprintf("add-%04d.example.com.", idx), "A", "10.0.0.1"),
				},
			}
			waiter, err := BatchRequestDnsChange("test-project", "test-zone", chg, "test-agent", cfg, fmt.Sprintf("add-%d", idx))
			if err != nil {
				errCh <- err
				return
			}
			if err := waiter.Wait(); err != nil {
				errCh <- err
			}
		}(i)
	}

	for i := 0; i < numDels; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			chg := &dns.Change{
				Deletions: []*dns.ResourceRecordSet{
					makeTestRRSet(fmt.Sprintf("del-%04d.example.com.", idx), "A", "10.0.0.2"),
				},
			}
			waiter, err := BatchRequestDnsChange("test-project", "test-zone", chg, "test-agent", cfg, fmt.Sprintf("del-%d", idx))
			if err != nil {
				errCh <- err
				return
			}
			if err := waiter.Wait(); err != nil {
				errCh <- err
			}
		}(i)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Fatalf("unexpected error from BatchRequestDnsChange: %v", err)
	}

	gotCreateCalls := atomic.LoadInt64(&createCalls)
	gotGetCalls := atomic.LoadInt64(&getCalls)

	if maxAdditionsSeen > maxDnsChangeAdditions {
		t.Errorf("batch exceeded max additions (%d): got %d", maxDnsChangeAdditions, maxAdditionsSeen)
	}
	if maxDeletionsSeen > maxDnsChangeDeletions {
		t.Errorf("batch exceeded max deletions (%d): got %d", maxDnsChangeDeletions, maxDeletionsSeen)
	}
	if totalAdditionsSeen != numAdds {
		t.Errorf("expected %d total additions, got %d", numAdds, totalAdditionsSeen)
	}
	if totalDeletionsSeen != numDels {
		t.Errorf("expected %d total deletions, got %d", numDels, totalDeletionsSeen)
	}
	// All 4,000 requests should have been batched into a tiny number of API calls (typically 3-5, definitely <= 10).
	if gotCreateCalls > 10 {
		t.Errorf("expected <= 10 batched changes.create calls for 4,000 records, got %d", gotCreateCalls)
	}
	// Each batch must poll Changes.Get once (shared across all subscribers in that batch), not 4,000 times!
	if gotGetCalls != gotCreateCalls {
		t.Errorf("expected Changes.Get to be called once per batch (%d), got %d", gotCreateCalls, gotGetCalls)
	}
}

func TestBatchRequestDnsChange_singleRetryOnBadRecord(t *testing.T) {
	var createCalls int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/changes") {
			var chg dns.Change
			if err := json.NewDecoder(r.Body).Decode(&chg); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			id := atomic.AddInt64(&createCalls, 1)
			for _, add := range chg.Additions {
				if add.Name == "bad.example.com." {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":{"code":400,"message":"Invalid rrdata for bad.example.com."}}`))
					return
				}
			}
			chg.Id = fmt.Sprintf("%d", id)
			chg.Status = "done"
			_ = json.NewEncoder(w).Encode(&chg)
			return
		}
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/changes/") {
			_ = json.NewEncoder(w).Encode(&dns.Change{Id: "1", Status: "done"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	cfg, cancel := newMockDnsConfig(t, server.URL, &transport_tpg.BatchingConfig{
		SendAfter:      100 * time.Millisecond,
		EnableBatching: true,
	})
	defer cancel()

	names := []string{"good1.example.com.", "bad.example.com.", "good2.example.com."}
	var wg sync.WaitGroup
	errs := make([]error, len(names))

	for i, name := range names {
		wg.Add(1)
		go func(idx int, n string) {
			defer wg.Done()
			chg := &dns.Change{
				Additions: []*dns.ResourceRecordSet{makeTestRRSet(n, "A", "10.0.0.1")},
			}
			waiter, err := BatchRequestDnsChange("test-project", "test-zone", chg, "test-agent", cfg, n)
			if err != nil {
				errs[idx] = err
				return
			}
			errs[idx] = waiter.Wait()
		}(i, name)
	}
	wg.Wait()

	if errs[0] != nil {
		t.Errorf("expected good1 to succeed after single retry, got: %v", errs[0])
	}
	if errs[1] == nil || !strings.Contains(errs[1].Error(), "Invalid rrdata") {
		t.Errorf("expected bad record to fail with Invalid rrdata, got: %v", errs[1])
	}
	if errs[2] != nil {
		t.Errorf("expected good2 to succeed after single retry, got: %v", errs[2])
	}
}

func TestBatchRequestDnsChange_concurrentChangeRetry(t *testing.T) {
	var attempts int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/changes") {
			if atomic.AddInt64(&attempts, 1) == 1 {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":{"code":409,"message":"Concurrent change"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(&dns.Change{Id: "1", Status: "done"})
			return
		}
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/changes/") {
			_ = json.NewEncoder(w).Encode(&dns.Change{Id: "1", Status: "done"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	cfg, cancel := newMockDnsConfig(t, server.URL, &transport_tpg.BatchingConfig{
		SendAfter:      50 * time.Millisecond,
		EnableBatching: true,
	})
	defer cancel()

	chg := &dns.Change{
		Additions: []*dns.ResourceRecordSet{makeTestRRSet("retry.example.com.", "A", "10.0.0.1")},
	}
	waiter, err := BatchRequestDnsChange("test-project", "test-zone", chg, "test-agent", cfg, "retry")
	if err != nil {
		t.Fatalf("expected retry on Concurrent change to succeed, got: %v", err)
	}
	if err := waiter.Wait(); err != nil {
		t.Fatalf("unexpected wait error: %v", err)
	}
	if got := atomic.LoadInt64(&attempts); got != 2 {
		t.Errorf("expected 2 attempts (1 conflict + 1 success), got %d", got)
	}
}

func TestBatchRequestDnsChange_batchingDisabled(t *testing.T) {
	var createCalls int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/changes") {
			id := atomic.AddInt64(&createCalls, 1)
			_ = json.NewEncoder(w).Encode(&dns.Change{Id: fmt.Sprintf("%d", id), Status: "done"})
			return
		}
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/changes/") {
			_ = json.NewEncoder(w).Encode(&dns.Change{Id: "1", Status: "done"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	cfg, cancel := newMockDnsConfig(t, server.URL, &transport_tpg.BatchingConfig{
		SendAfter:      500 * time.Millisecond,
		EnableBatching: false,
	})
	defer cancel()

	const numReqs = 5
	var wg sync.WaitGroup
	for i := 0; i < numReqs; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			chg := &dns.Change{
				Additions: []*dns.ResourceRecordSet{
					makeTestRRSet(fmt.Sprintf("nobatch-%d.example.com.", idx), "A", "10.0.0.1"),
				},
			}
			waiter, err := BatchRequestDnsChange("test-project", "test-zone", chg, "test-agent", cfg, fmt.Sprintf("nobatch-%d", idx))
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if err := waiter.Wait(); err != nil {
				t.Errorf("unexpected wait error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if got := atomic.LoadInt64(&createCalls); got != numReqs {
		t.Errorf("expected %d individual changes.create calls when batching disabled, got %d", numReqs, got)
	}
}
