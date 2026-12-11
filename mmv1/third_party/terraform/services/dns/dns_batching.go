package dns

import (
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	"google.golang.org/api/dns/v1"
	"google.golang.org/api/googleapi"
)

const (
	batchKeyTmplDnsChanges = "dns:projects/%s/managedZones/%s/changes"
	// Cloud DNS limits each dns.changes.create API call to at most 1,000 additions,
	// 1,000 deletions, and 100,000 bytes of total rrdata by default.
	// See https://cloud.google.com/dns/quotas#change_limits
	maxDnsChangeAdditions  = 1000
	maxDnsChangeDeletions  = 1000
	maxDnsChangeRrdataSize = 100000
	dnsChangeBatchTimeout  = 30 * time.Minute
)

type dnsRecordKey struct {
	name  string
	rType string
}

type dnsChangeBatch struct {
	change     *dns.Change
	rrdataSize int
	keys       map[dnsRecordKey]struct{}
	// shared is true for the original per-request batch body so that combining
	// allocates a fresh accumulator and never mutates the subscriber's original
	// single request body (needed if the batch fails and falls back to single retries).
	shared bool
}

func (b *dnsChangeBatch) String() string {
	if b == nil || b.change == nil {
		return "dnsChangeBatch{nil}"
	}
	return fmt.Sprintf("dnsChangeBatch{additions: %d, deletions: %d, rrdataSize: %d}",
		len(b.change.Additions), len(b.change.Deletions), b.rrdataSize)
}

// dnsBatchChangeWaiter wraps a Cloud DNS Change returned by a (possibly batched)
// dns.changes.create API call so that all subscribers in the batch share a single
// DnsChangeWaiter polling loop.
type dnsBatchChangeWaiter struct {
	service     *dns.Service
	change      *dns.Change
	project     string
	managedZone string
	sleepUnit   time.Duration

	once sync.Once
	err  error
}

func (w *dnsBatchChangeWaiter) Wait() error {
	w.once.Do(func() {
		waiter := &DnsChangeWaiter{
			Service:     w.service,
			Change:      w.change,
			Project:     w.project,
			ManagedZone: w.managedZone,
			SleepUnit:   w.sleepUnit,
		}
		_, w.err = waiter.Conf().WaitForState()
	})
	return w.err
}

func newDnsChangeBatch(chg *dns.Change) *dnsChangeBatch {
	if chg == nil {
		chg = &dns.Change{}
	}
	keys := make(map[dnsRecordKey]struct{}, len(chg.Additions)+len(chg.Deletions))
	for _, rrset := range chg.Additions {
		if rrset != nil {
			keys[dnsRecordKey{name: strings.ToLower(rrset.Name), rType: strings.ToUpper(rrset.Type)}] = struct{}{}
		}
	}
	for _, rrset := range chg.Deletions {
		if rrset != nil {
			keys[dnsRecordKey{name: strings.ToLower(rrset.Name), rType: strings.ToUpper(rrset.Type)}] = struct{}{}
		}
	}
	return &dnsChangeBatch{
		change:     chg,
		rrdataSize: computeChangeRrdataSize(chg),
		keys:       keys,
		shared:     true,
	}
}

func computeRrsetRrdataSize(rrset *dns.ResourceRecordSet) int {
	if rrset == nil {
		return 0
	}
	size := 0
	for _, rrdata := range rrset.Rrdatas {
		size += len(rrdata)
	}
	if rrset.RoutingPolicy != nil {
		if rrset.RoutingPolicy.Wrr != nil {
			for _, item := range rrset.RoutingPolicy.Wrr.Items {
				if item == nil {
					continue
				}
				for _, rrdata := range item.Rrdatas {
					size += len(rrdata)
				}
			}
		}
		if rrset.RoutingPolicy.Geo != nil {
			for _, item := range rrset.RoutingPolicy.Geo.Items {
				if item == nil {
					continue
				}
				for _, rrdata := range item.Rrdatas {
					size += len(rrdata)
				}
			}
		}
		if rrset.RoutingPolicy.PrimaryBackup != nil && rrset.RoutingPolicy.PrimaryBackup.BackupGeoTargets != nil {
			for _, item := range rrset.RoutingPolicy.PrimaryBackup.BackupGeoTargets.Items {
				if item == nil {
					continue
				}
				for _, rrdata := range item.Rrdatas {
					size += len(rrdata)
				}
			}
		}
	}
	return size
}

func computeChangeRrdataSize(chg *dns.Change) int {
	if chg == nil {
		return 0
	}
	size := 0
	for _, rrset := range chg.Additions {
		size += computeRrsetRrdataSize(rrset)
	}
	for _, rrset := range chg.Deletions {
		size += computeRrsetRrdataSize(rrset)
	}
	return size
}

func canCombineDnsChanges(currRaw interface{}, toAddRaw interface{}) bool {
	curr, ok := currRaw.(*dnsChangeBatch)
	if !ok {
		return true
	}
	toAdd, ok := toAddRaw.(*dnsChangeBatch)
	if !ok {
		return true
	}

	if len(curr.change.Additions)+len(toAdd.change.Additions) > maxDnsChangeAdditions {
		return false
	}
	if len(curr.change.Deletions)+len(toAdd.change.Deletions) > maxDnsChangeDeletions {
		return false
	}
	if curr.rrdataSize+toAdd.rrdataSize > maxDnsChangeRrdataSize {
		return false
	}
	for k := range toAdd.keys {
		if _, exists := curr.keys[k]; exists {
			return false
		}
	}
	return true
}

func combineDnsChanges(currRaw interface{}, toAddRaw interface{}) (interface{}, error) {
	curr, ok := currRaw.(*dnsChangeBatch)
	if !ok {
		return nil, fmt.Errorf("expected batch body type to be *dnsChangeBatch, got %T. This is a provider error", currRaw)
	}
	toAdd, ok := toAddRaw.(*dnsChangeBatch)
	if !ok {
		return nil, fmt.Errorf("expected new request body type to be *dnsChangeBatch, got %T. This is a provider error", toAddRaw)
	}

	if curr.shared {
		additions := make([]*dns.ResourceRecordSet, 0, len(curr.change.Additions)+len(toAdd.change.Additions))
		additions = append(additions, curr.change.Additions...)
		additions = append(additions, toAdd.change.Additions...)

		deletions := make([]*dns.ResourceRecordSet, 0, len(curr.change.Deletions)+len(toAdd.change.Deletions))
		deletions = append(deletions, curr.change.Deletions...)
		deletions = append(deletions, toAdd.change.Deletions...)

		keys := make(map[dnsRecordKey]struct{}, len(curr.keys)+len(toAdd.keys))
		for k := range curr.keys {
			keys[k] = struct{}{}
		}
		for k := range toAdd.keys {
			keys[k] = struct{}{}
		}

		return &dnsChangeBatch{
			change: &dns.Change{
				Additions: additions,
				Deletions: deletions,
			},
			rrdataSize: curr.rrdataSize + toAdd.rrdataSize,
			keys:       keys,
			shared:     false,
		}, nil
	}

	curr.change.Additions = append(curr.change.Additions, toAdd.change.Additions...)
	curr.change.Deletions = append(curr.change.Deletions, toAdd.change.Deletions...)
	curr.rrdataSize += toAdd.rrdataSize
	for k := range toAdd.keys {
		curr.keys[k] = struct{}{}
	}
	return curr, nil
}

func sortResourceRecordSets(rrsets []*dns.ResourceRecordSet) []*dns.ResourceRecordSet {
	if len(rrsets) <= 1 {
		return rrsets
	}
	sorted := make([]*dns.ResourceRecordSet, len(rrsets))
	copy(sorted, rrsets)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Name != sorted[j].Name {
			return sorted[i].Name < sorted[j].Name
		}
		if sorted[i].Type != sorted[j].Type {
			return sorted[i].Type < sorted[j].Type
		}
		if sorted[i].Ttl != sorted[j].Ttl {
			return sorted[i].Ttl < sorted[j].Ttl
		}
		return strings.Join(sorted[i].Rrdatas, "\x00") < strings.Join(sorted[j].Rrdatas, "\x00")
	})
	return sorted
}

func isDnsConcurrentChangeError(err error) (bool, string) {
	var gerr *googleapi.Error
	if errors.As(err, &gerr) && gerr != nil {
		if gerr.Code == 409 && strings.Contains(gerr.Message, "Concurrent change") {
			return true, "Waiting for concurrent Cloud DNS change to finish"
		}
	}
	return false, ""
}

func sendDnsChangeBatch(config *transport_tpg.Config, project, zone, userAgent string) transport_tpg.BatcherSendFunc {
	return func(_ string, body interface{}) (interface{}, error) {
		batch, ok := body.(*dnsChangeBatch)
		if !ok {
			return nil, fmt.Errorf("expected batch body type to be *dnsChangeBatch, got %T. This is a provider error", body)
		}

		reqChg := &dns.Change{
			Additions: sortResourceRecordSets(batch.change.Additions),
			Deletions: sortResourceRecordSets(batch.change.Deletions),
		}

		// Serialize Changes.Create per managed zone to avoid Cloud DNS concurrent change conflicts.
		zoneLockName := fmt.Sprintf("projects/%s/managedZones/%s/changes", project, zone)
		transport_tpg.MutexStore.Lock(zoneLockName)
		defer transport_tpg.MutexStore.Unlock(zoneLockName)

		log.Printf("[DEBUG] DNS Record batched change request for %s/%s (%d additions, %d deletions)",
			project, zone, len(reqChg.Additions), len(reqChg.Deletions))

		svc := NewClient(config, userAgent)
		var createdChg *dns.Change
		err := transport_tpg.Retry(transport_tpg.RetryOptions{
			RetryFunc: func() error {
				var reqErr error
				createdChg, reqErr = svc.Changes.Create(project, zone, reqChg).Do()
				return reqErr
			},
			Timeout:              5 * time.Minute,
			ErrorRetryPredicates: []transport_tpg.RetryErrorPredicateFunc{isDnsConcurrentChangeError},
		})
		if err != nil {
			return nil, err
		}

		return &dnsBatchChangeWaiter{
			service:     svc,
			change:      createdChg,
			project:     project,
			managedZone: zone,
			sleepUnit:   config.SleepUnit,
		}, nil
	}
}

// BatchRequestDnsChange batches concurrent Cloud DNS Change requests for the same
// project and managed zone into fewer dns.changes.create API calls, respecting
// Cloud DNS per-change addition, deletion, and rrdata size limits.
func BatchRequestDnsChange(project, zone string, chg *dns.Change, userAgent string, config *transport_tpg.Config, debugId string) (*dnsBatchChangeWaiter, error) {
	batchBody := newDnsChangeBatch(chg)
	resourceName := fmt.Sprintf("projects/%s/managedZones/%s", project, zone)
	sendF := sendDnsChangeBatch(config, project, zone, userAgent)

	var resp interface{}
	var err error
	if config.RequestBatcherDns == nil {
		resp, err = sendF(resourceName, batchBody)
	} else {
		req := &transport_tpg.BatchRequest{
			ResourceName: resourceName,
			Body:         batchBody,
			CombineF:     combineDnsChanges,
			CanCombineF:  canCombineDnsChanges,
			SendF:        sendF,
			DebugId:      debugId,
		}
		batchKey := fmt.Sprintf(batchKeyTmplDnsChanges, project, zone)
		resp, err = config.RequestBatcherDns.SendRequestWithTimeout(batchKey, req, dnsChangeBatchTimeout)
	}
	if err != nil {
		return nil, err
	}

	waiter, ok := resp.(*dnsBatchChangeWaiter)
	if !ok {
		return nil, fmt.Errorf("expected response type to be *dnsBatchChangeWaiter, got %T. This is a provider error", resp)
	}
	return waiter, nil
}
