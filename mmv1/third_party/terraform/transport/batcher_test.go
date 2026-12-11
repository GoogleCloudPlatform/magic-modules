package transport

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRequestBatcher_batchSingle(t *testing.T) {
	testBasicCountBatches(t, "test-single", 1)
}

func TestRequestBatcher_batchMultiple(t *testing.T) {
	testBasicCountBatches(t, "test-multiple", 10)
}

func TestRequestBatcher_disableBatching(t *testing.T) {
	testBatcher := NewRequestBatcher(
		"testBatcher",
		context.Background(),
		&BatchingConfig{
			SendAfter:      time.Duration(1) * time.Second,
			EnableBatching: false,
		})

	testCombine := func(currV interface{}, toAddV interface{}) (interface{}, error) {
		return currV.(int) + toAddV.(int), nil
	}

	testSendBatch := func(name string, body interface{}) (interface{}, error) {
		return fmt.Sprintf("%s: %d", name, body), nil
	}

	wg := sync.WaitGroup{}
	wg.Add(3)

	for i := 0; i < 3; i++ {
		go func(idx int) {
			defer wg.Done()

			req := &BatchRequest{
				DebugId:      fmt.Sprintf("Test Single Requests #%d", idx),
				ResourceName: "testNoBatching",
				Body:         1,
				CombineF:     testCombine,
				SendF:        testSendBatch,
			}

			respV, err := testBatcher.SendRequestWithTimeout(
				"testDisableBatching", req, time.Duration(1)*time.Second)
			if err != nil {
				t.Errorf("got unexpected error %s", err)
			}
			resp, ok := respV.(string)
			if !ok {
				t.Errorf("test returned an non-string response: %v", resp)
			}
			if resp != "testNoBatching: 1" {
				t.Errorf("expected single request response, got %s", resp)
			}
		}(i)
	}
}

func TestRequestBatcher_errInCombine(t *testing.T) {
	testBatcher := NewRequestBatcher(
		"testBatcher",
		context.Background(),
		&BatchingConfig{
			SendAfter:      time.Duration(5) * time.Second,
			EnableBatching: true,
		})

	combineErrText := "this is an expected error in combine"
	testCombine := func(_ interface{}, _ interface{}) (interface{}, error) {
		return nil, errors.New(combineErrText)
	}

	// sendBatchF is no-op
	testSendBatch := func(_ string, _ interface{}) (interface{}, error) {
		return nil, nil
	}

	wg := sync.WaitGroup{}
	wg.Add(2)

	// First call should no-op.
	go func() {
		defer wg.Done()

		req := &BatchRequest{
			DebugId:      "errInCombine first",
			ResourceName: "test-resource",
			Body:         nil,
			CombineF:     testCombine,
			SendF:        testSendBatch,
		}

		_, err := testBatcher.SendRequestWithTimeout("testCombineErr", req, time.Duration(10)*time.Second)
		if err != nil {
			t.Errorf("expected no error, got: %s", err)
		}
	}()

	// Second call should fail when being combined with original batch
	go func() {
		time.Sleep(time.Second)
		defer wg.Done()

		req := &BatchRequest{
			DebugId:      "errInCombine second",
			ResourceName: "test-resource",
			Body:         nil,
			CombineF:     testCombine,
			SendF:        testSendBatch,
		}

		_, err := testBatcher.SendRequestWithTimeout("testCombineErr", req, time.Duration(10)*time.Second)
		if err == nil {
			t.Errorf("expected error, got none")
		} else if !strings.Contains(err.Error(), combineErrText) {
			t.Errorf("error does not contain expected error %s. Got: %s", combineErrText, err)
		}
	}()

	wg.Wait()
}

func TestRequestBatcher_errInSend(t *testing.T) {
	testBatcher := NewRequestBatcher(
		"testBatcher",
		context.Background(),
		&BatchingConfig{
			SendAfter:      time.Duration(5) * time.Second,
			EnableBatching: true,
		})

	// combineF keeps track of the batched indexes
	testCombine := func(body interface{}, toAdd interface{}) (interface{}, error) {
		return append(body.([]int), toAdd.([]int)...), nil
	}

	failIdx := 0
	testResource := "RESOURCE-SEND-ERROR"
	expectedErrMsg := fmt.Sprintf("Error - batch %q contains idx %d", testResource, failIdx)

	testSendBatch := func(resourceName string, body interface{}) (interface{}, error) {
		log.Printf("[DEBUG] sendBatch body: %+v", body)
		for _, v := range body.([]int) {
			if v == failIdx {
				return nil, fmt.Errorf("%s", expectedErrMsg)
			}
		}
		return nil, nil
	}

	numRequests := 3

	wg := sync.WaitGroup{}
	wg.Add(numRequests)

	for i := 0; i < numRequests; i++ {
		go func(idx int) {
			defer wg.Done()

			req := &BatchRequest{
				DebugId:      fmt.Sprintf("sendError %d", idx),
				ResourceName: testResource,
				Body:         []int{idx},
				CombineF:     testCombine,
				SendF:        testSendBatch,
			}

			_, err := testBatcher.SendRequestWithTimeout("batchSendError", req, time.Duration(10)*time.Second)
			// Requests without index 0 should have succeeded
			if idx == failIdx {
				// We expect an error
				if err == nil {
					t.Errorf("expected error for request %d, got none", idx)
				}
				// Check error message
				if !strings.Contains(err.Error(), expectedErrMsg) {
					t.Errorf("expected error %q to contain %q", err, expectedErrMsg)
				}
			} else {

				// We shouldn't get error for non-failure index
				if err != nil {
					t.Errorf("expected request %d to succeed, got error: %v", idx, err)
				}
			}
		}(i)
	}

	wg.Wait()
}

func TestRequestBatcher_errTimeout(t *testing.T) {
	testBatcher := NewRequestBatcher(
		"testBatcher",
		context.Background(),
		&BatchingConfig{
			SendAfter:      time.Duration(5) * time.Second,
			EnableBatching: true,
		})

	testResource := "resource for send error"

	// no-op
	testCombine := func(v interface{}, _ interface{}) (interface{}, error) {
		return v, nil
	}
	// no-op
	testSendBatch := func(resourceName string, cnt interface{}) (interface{}, error) {
		return nil, nil
	}

	wg := sync.WaitGroup{}
	wg.Add(1)

	go func() {
		defer wg.Done()

		req := &BatchRequest{
			DebugId:      fmt.Sprintf("timeout test"),
			ResourceName: testResource,
			Body:         1,
			CombineF:     testCombine,
			SendF:        testSendBatch,
		}

		_, err := testBatcher.SendRequestWithTimeout("batchTimeout", req, time.Duration(1)*time.Second)
		if err == nil {
			t.Errorf("expected error, got none")
		} else if !strings.Contains(err.Error(), "timed out") {
			t.Errorf("expected timeout error, got %v", err)
		}
	}()

	wg.Wait()
}

func testBasicCountBatches(t *testing.T, testName string, numBatches int) {
	testBatcher := NewRequestBatcher(
		"testBatcher",
		context.Background(),
		&BatchingConfig{
			SendAfter:      time.Duration(1) * time.Second,
			EnableBatching: true,
		})

	testCombine := func(currV interface{}, toAddV interface{}) (interface{}, error) {
		return currV.(int) + toAddV.(int), nil
	}

	testSendBatch := func(name string, body interface{}) (interface{}, error) {
		return fmt.Sprintf("%s: %d", name, body), nil
	}

	wg := sync.WaitGroup{}
	wg.Add(numBatches)

	for i := 0; i < numBatches; i++ {
		go func(idx int) {
			defer wg.Done()

			req := &BatchRequest{
				DebugId:      fmt.Sprintf("Test '%s' Request #%d", testName, idx),
				ResourceName: testName,
				Body:         1,
				CombineF:     testCombine,
				SendF:        testSendBatch,
			}

			respV, err := testBatcher.SendRequestWithTimeout("testBatching", req, time.Duration(6)*time.Second)
			if err != nil {
				t.Errorf("got unexpected error %s", err)
			}
			resp, ok := respV.(string)
			if !ok {
				t.Errorf("test returned an non-string response: %v", resp)
			}
			expected := fmt.Sprintf("%s: %d", testName, numBatches)
			if resp != expected {
				t.Errorf("expected response %s, got %s", expected, resp)
			}
		}(i)
	}
}

func TestRequestBatcher_canCombineFlushesEarly(t *testing.T) {
	testBatcher := NewRequestBatcher(
		"testBatcher",
		context.Background(),
		&BatchingConfig{
			SendAfter:      200 * time.Millisecond,
			EnableBatching: true,
		})

	const maxBatchSize = 3
	const totalRequests = 7

	var mu sync.Mutex
	var batchSizes []int

	canCombine := func(currV interface{}, toAddV interface{}) bool {
		return len(currV.([]int))+len(toAddV.([]int)) <= maxBatchSize
	}

	combine := func(currV interface{}, toAddV interface{}) (interface{}, error) {
		curr := currV.([]int)
		toAdd := toAddV.([]int)
		combined := make([]int, 0, len(curr)+len(toAdd))
		combined = append(combined, curr...)
		combined = append(combined, toAdd...)
		return combined, nil
	}

	sendBatch := func(name string, body interface{}) (interface{}, error) {
		items := body.([]int)
		mu.Lock()
		batchSizes = append(batchSizes, len(items))
		mu.Unlock()
		return len(items), nil
	}

	var wg sync.WaitGroup
	wg.Add(totalRequests)
	for i := 0; i < totalRequests; i++ {
		go func(idx int) {
			defer wg.Done()
			req := &BatchRequest{
				DebugId:      fmt.Sprintf("earlyFlush #%d", idx),
				ResourceName: "testEarlyFlush",
				Body:         []int{idx},
				CanCombineF:  canCombine,
				CombineF:     combine,
				SendF:        sendBatch,
			}
			respV, err := testBatcher.SendRequestWithTimeout("earlyFlushKey", req, 5*time.Second)
			if err != nil {
				t.Errorf("request %d unexpected error: %v", idx, err)
				return
			}
			size, ok := respV.(int)
			if !ok || size < 1 || size > maxBatchSize {
				t.Errorf("request %d got invalid batch size response: %v", idx, respV)
			}
		}(i)
	}
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	totalSent := 0
	for _, s := range batchSizes {
		if s > maxBatchSize {
			t.Errorf("batch exceeded max size %d: got %d", maxBatchSize, s)
		}
		totalSent += s
	}
	if totalSent != totalRequests {
		t.Errorf("expected %d total items sent, got %d across batches %v", totalRequests, totalSent, batchSizes)
	}
	if len(batchSizes) != 3 {
		t.Errorf("expected 3 batches for %d items with max size %d, got %d (%v)", totalRequests, maxBatchSize, len(batchSizes), batchSizes)
	}
}

func TestRequestBatcher_canCombinePartialFailureRetryIsolation(t *testing.T) {
	testBatcher := NewRequestBatcher(
		"testBatcher",
		context.Background(),
		&BatchingConfig{
			SendAfter:      200 * time.Millisecond,
			EnableBatching: true,
		})

	const maxBatchSize = 2
	const failIdx = 2

	var mu sync.Mutex
	sentCounts := make(map[int]int)

	canCombine := func(currV interface{}, toAddV interface{}) bool {
		return len(currV.([]int))+len(toAddV.([]int)) <= maxBatchSize
	}

	combine := func(currV interface{}, toAddV interface{}) (interface{}, error) {
		curr := currV.([]int)
		toAdd := toAddV.([]int)
		combined := make([]int, 0, len(curr)+len(toAdd))
		combined = append(combined, curr...)
		combined = append(combined, toAdd...)
		return combined, nil
	}

	sendBatch := func(name string, body interface{}) (interface{}, error) {
		items := body.([]int)
		mu.Lock()
		for _, item := range items {
			sentCounts[item]++
		}
		mu.Unlock()
		for _, item := range items {
			if item == failIdx {
				return nil, fmt.Errorf("failed item %d", failIdx)
			}
		}
		return "ok", nil
	}

	var wg sync.WaitGroup
	// Register requests 0 and 1 first (Batch 1 - succeeds), then 2 and 3 (Batch 2 - fails and retries).
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req := &BatchRequest{
				DebugId:      fmt.Sprintf("partialFail #%d", idx),
				ResourceName: "testPartialFail",
				Body:         []int{idx},
				CanCombineF:  canCombine,
				CombineF:     combine,
				SendF:        sendBatch,
			}
			_, err := testBatcher.SendRequestWithTimeout("partialFailKey", req, 5*time.Second)
			if idx == failIdx {
				if err == nil || !strings.Contains(err.Error(), "failed item 2") {
					t.Errorf("expected error for item %d, got: %v", idx, err)
				}
			} else if err != nil {
				t.Errorf("expected success for item %d, got: %v", idx, err)
			}
		}(i)
		if i == 1 {
			// Give goroutines 0 and 1 a moment to register into Batch 1 before 2 and 3 arrive.
			time.Sleep(30 * time.Millisecond)
		}
	}
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	// Items 0 and 1 (in the first batch) must have been sent only once (never retried when batch 2 failed).
	if sentCounts[0] != 1 || sentCounts[1] != 1 {
		t.Errorf("expected items 0 and 1 to be sent exactly once, got counts: %v", sentCounts)
	}
	// Item 2 (failing item in batch 2) must have been tried once in batch and once in single retry.
	if sentCounts[2] != 2 {
		t.Errorf("expected failing item 2 to be tried twice, got %d (counts: %v)", sentCounts[2], sentCounts)
	}
}

func TestRequestBatcher_stopCancelsPending(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	testBatcher := NewRequestBatcher(
		"testBatcher",
		ctx,
		&BatchingConfig{
			SendAfter:      10 * time.Second,
			EnableBatching: true,
		})

	req := &BatchRequest{
		DebugId:      "cancelTest",
		ResourceName: "res",
		Body:         1,
		CombineF:     func(a, b interface{}) (interface{}, error) { return a, nil },
		SendF:        func(string, interface{}) (interface{}, error) { return "ok", nil },
	}

	errCh := make(chan error, 1)
	go func() {
		_, err := testBatcher.SendRequestWithTimeout("cancelKey", req, 15*time.Second)
		errCh <- err
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "canceled") {
			t.Errorf("expected cancellation error, got: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for canceled request to return")
	}
}
