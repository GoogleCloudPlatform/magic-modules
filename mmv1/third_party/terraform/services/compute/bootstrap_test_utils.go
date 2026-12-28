package compute

import (
	"fmt"
	"log"
	"maps"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const SharedTestNetworkPrefix = "tf-bootstrap-net-"

// BootstrapSharedTestNetwork will return a persistent compute network for a
// test or set of tests.
//
// Usage 1
// Resources like service_networking_connection use a consumer network and
// create a complementing tenant network which we don't control. These tenant
// networks never get cleaned up and they can accumulate to the point where a
// limit is reached for the organization. By reusing a consumer network across
// test runs, we can reduce the number of tenant networks that are needed.
// See b/146351146 for more context.
//
// Usage 2
// Bootstrap networks used in tests (gke clusters, dataproc clusters...)
// to avoid traffic to the default network
//
// testId specifies the test for which a shared network is used/initialized.
// Note that if the network is being used for a service_networking_connection,
// the same testId should generally not be used across tests, to avoid race
// conditions where multiple tests attempt to modify the connection at once.
//
// Returns the name of a network, creating it if it hasn't been created in the
// test project.
func BootstrapSharedTestNetwork(t *testing.T, testId string) string {
	project := envvar.GetTestProjectFromEnv()
	networkName := SharedTestNetworkPrefix + testId
	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return networkName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	log.Printf("[DEBUG] Getting shared test network %q", networkName)
	networkUrl := fmt.Sprintf("%sprojects/%s/global/networks/%s", transport_tpg.BaseUrl(Product, config), project, networkName)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    networkUrl,
		UserAgent: config.UserAgent,
	})
	if err != nil && transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		log.Printf("[DEBUG] Network %q not found, bootstrapping", networkName)
		url := fmt.Sprintf("%sprojects/%s/global/networks", transport_tpg.BaseUrl(Product, config), project)
		netObj := map[string]interface{}{
			"name":                  networkName,
			"autoCreateSubnetworks": false,
		}

		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "POST",
			Project:   project,
			RawURL:    url,
			UserAgent: config.UserAgent,
			Body:      netObj,
			Timeout:   4 * time.Minute,
		})
		if err != nil {
			t.Fatalf("Error bootstrapping shared test network %q: %s", networkName, err)
		}

		log.Printf("[DEBUG] Waiting for network creation to finish")
		err = ComputeOperationWaitTime(config, res, project, "Error bootstrapping shared test network", config.UserAgent, 4*time.Minute)
		if err != nil {
			t.Fatalf("Error bootstrapping shared test network %q: %s", networkName, err)
		}
	}

	network, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    networkUrl,
		UserAgent: config.UserAgent,
	})
	if err != nil {
		t.Errorf("Error getting shared test network %q: %s", networkName, err)
	}
	if network == nil {
		t.Fatalf("Error getting shared test network %q: is nil", networkName)
	}
	return network["name"].(string)
}

type AddressSettings struct {
	PrefixLength int
}

func AddressWithPrefixLength(prefixLength int) func(*AddressSettings) {
	return func(settings *AddressSettings) {
		settings.PrefixLength = prefixLength
	}
}

func NewAddressSettings(options ...func(*AddressSettings)) *AddressSettings {
	settings := &AddressSettings{
		PrefixLength: 16, // default prefix length
	}

	for _, o := range options {
		o(settings)
	}
	return settings
}

const SharedTestGlobalAddressPrefix = "tf-bootstrap-addr-"

// params are the functions to set compute global address
func BootstrapSharedTestGlobalAddress(t *testing.T, testId string, params ...func(*AddressSettings)) string {
	project := envvar.GetTestProjectFromEnv()
	addressName := SharedTestGlobalAddressPrefix + testId
	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return addressName
	}
	networkName := BootstrapSharedTestNetwork(t, testId)
	networkId := fmt.Sprintf("projects/%v/global/networks/%v", project, networkName)

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	log.Printf("[DEBUG] Getting shared test global address %q", addressName)
	addressUrl := fmt.Sprintf("%sprojects/%s/global/addresses/%s", transport_tpg.BaseUrl(Product, config), project, addressName)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    addressUrl,
		UserAgent: config.UserAgent,
	})
	if err != nil && transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		log.Printf("[DEBUG] Global address %q not found, bootstrapping", addressName)
		url := fmt.Sprintf("%sprojects/%s/global/addresses", transport_tpg.BaseUrl(Product, config), project)

		settings := NewAddressSettings(params...)

		netObj := map[string]interface{}{
			"name":          addressName,
			"address_type":  "INTERNAL",
			"purpose":       "VPC_PEERING",
			"prefix_length": settings.PrefixLength,
			"network":       networkId,
		}

		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "POST",
			Project:   project,
			RawURL:    url,
			UserAgent: config.UserAgent,
			Body:      netObj,
			Timeout:   4 * time.Minute,
		})
		if err != nil {
			t.Fatalf("Error bootstrapping shared test global address %q: %s", addressName, err)
		}

		log.Printf("[DEBUG] Waiting for global address creation to finish")
		err = ComputeOperationWaitTime(config, res, project, "Error bootstrapping shared test global address", config.UserAgent, 4*time.Minute)
		if err != nil {
			t.Fatalf("Error bootstrapping shared test global address %q: %s", addressName, err)
		}
	}

	address, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    addressUrl,
		UserAgent: config.UserAgent,
	})
	if err != nil {
		t.Errorf("Error getting shared test global address %q: %s", addressName, err)
	}
	if address == nil {
		t.Fatalf("Error getting shared test global address %q: is nil", addressName)
	}
	return address["name"].(string)
}

func BootstrapSubnet(t *testing.T, subnetName string, networkName string) string {
	return BootstrapSubnetWithOverrides(t, subnetName, networkName, make(map[string]interface{}))
}

func BootstrapSubnetInRegion(t *testing.T, subnetName string, networkName string, region string, ipCidrRange string) string {
	return BootstrapSubnetWithOverrides(t, subnetName, networkName, map[string]interface{}{
		"region":      region,
		"ipCidrRange": ipCidrRange,
	})
}

func BootstrapSubnetWithOverrides(t *testing.T, subnetName string, networkName string, subnetOptions map[string]interface{}) string {
	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return subnetName
	}
	projectID := envvar.GetTestProjectFromEnv()
	region := envvar.GetTestRegionFromEnv()
	if r, ok := subnetOptions["region"].(string); ok && r != "" {
		region = r
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		t.Fatal("Could not bootstrap config.")
	}

	// In order to create a networkAttachment we need to bootstrap a subnet.
	subnetUrl := fmt.Sprintf("%sprojects/%s/regions/%s/subnetworks/%s", transport_tpg.BaseUrl(Product, config), projectID, region, subnetName)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    subnetUrl,
		UserAgent: config.UserAgent,
	})
	if err != nil && transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		log.Printf("[DEBUG] Subnet %q not found, bootstrapping", subnetName)

		networkUrl := fmt.Sprintf("%sprojects/%s/global/networks/%s", transport_tpg.BaseUrl(Product, config), projectID, networkName)
		url := fmt.Sprintf("%sprojects/%s/regions/%s/subnetworks", transport_tpg.BaseUrl(Product, config), projectID, region)

		defaultSubnetObj := map[string]interface{}{
			"name":        subnetName,
			"region":      region,
			"network":     networkUrl,
			"ipCidrRange": "10.77.0.0/20",
		}

		if len(subnetOptions) != 0 {
			maps.Copy(defaultSubnetObj, subnetOptions)
		}

		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "POST",
			Project:   projectID,
			RawURL:    url,
			UserAgent: config.UserAgent,
			Body:      defaultSubnetObj,
			Timeout:   4 * time.Minute,
		})

		log.Printf("[DEBUG] Response is, %s", res)
		if err != nil {
			t.Fatalf("Error bootstrapping test subnet %s: %s", subnetName, err)
		}

		log.Printf("[DEBUG] Waiting for network creation to finish")
		err = ComputeOperationWaitTime(config, res, projectID, "Error bootstrapping test subnet", config.UserAgent, 4*time.Minute)
		if err != nil {
			t.Fatalf("Error bootstrapping test subnet %s: %s", subnetName, err)
		}
	}

	subnet, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    subnetUrl,
		UserAgent: config.UserAgent,
	})

	if subnet == nil {
		t.Fatalf("Error getting test subnet %s: is nil", subnetName)
	}

	if err != nil {
		t.Fatalf("Error getting test subnet %s: %s", subnetName, err)
	}
	return subnet["name"].(string)
}

func BootstrapNetworkAttachment(t *testing.T, networkAttachmentName string, subnetName string) string {
	return BootstrapNetworkAttachmentInRegion(t, networkAttachmentName, subnetName, envvar.GetTestRegionFromEnv())
}

func BootstrapNetworkAttachmentInRegion(t *testing.T, networkAttachmentName string, subnetName string, region string) string {
	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return networkAttachmentName
	}
	projectID := envvar.GetTestProjectFromEnv()

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	networkAttachmentUrl := fmt.Sprintf("%sprojects/%s/regions/%s/networkAttachments/%s", transport_tpg.BaseUrl(Product, config), projectID, region, networkAttachmentName)
	networkAttachment, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    networkAttachmentUrl,
		UserAgent: config.UserAgent,
	})
	if err != nil && transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		// Create Network Attachment Here.
		log.Printf("[DEBUG] Network Attachment %s not found, bootstrapping", networkAttachmentName)
		url := fmt.Sprintf("%sprojects/%s/regions/%s/networkAttachments", transport_tpg.BaseUrl(Product, config), projectID, region)

		subnetURL := fmt.Sprintf("%sprojects/%s/regions/%s/subnetworks/%s", transport_tpg.BaseUrl(Product, config), projectID, region, subnetName)
		networkAttachmentObj := map[string]interface{}{
			"name":                 networkAttachmentName,
			"region":               region,
			"subnetworks":          []string{subnetURL},
			"connectionPreference": "ACCEPT_AUTOMATIC",
		}

		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "POST",
			Project:   projectID,
			RawURL:    url,
			UserAgent: config.UserAgent,
			Body:      networkAttachmentObj,
			Timeout:   4 * time.Minute,
		})
		if err != nil {
			t.Fatalf("Error bootstrapping test Network Attachment %s: %s", networkAttachmentName, err)
		}

		log.Printf("[DEBUG] Waiting for network creation to finish")
		err = ComputeOperationWaitTime(config, res, projectID, "Error bootstrapping shared test subnet", config.UserAgent, 4*time.Minute)
		if err != nil {
			t.Fatalf("Error bootstrapping test Network Attachment %s: %s", networkAttachmentName, err)
		}
	}

	networkAttachment, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    networkAttachmentUrl,
		UserAgent: config.UserAgent,
	})

	if networkAttachment == nil {
		t.Fatalf("Error getting test network attachment %s: is nil", networkAttachmentName)
	}

	if err != nil {
		t.Fatalf("Error getting test Network Attachment %s: %s", networkAttachmentName, err)
	}

	return networkAttachment["name"].(string)
}

const SharedStoragePoolPrefix = "tf-bootstrap-storage-pool-"

func BootstrapComputeStoragePool(t *testing.T, storagePoolName, storagePoolType string) string {
	return BootstrapComputeStoragePoolInZone(t, storagePoolName, storagePoolType, envvar.GetTestZoneFromEnv())
}

func BootstrapComputeStoragePoolInZone(t *testing.T, storagePoolName, storagePoolType, zone string) string {
	projectID := envvar.GetTestProjectFromEnv()

	storagePoolName = SharedStoragePoolPrefix + storagePoolType + "-" + storagePoolName
	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return fmt.Sprintf("projects/%s/zones/%s/storagePools/%s", projectID, zone, storagePoolName)
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		t.Fatal("Could not bootstrap config.")
	}

	storagePoolUrl := fmt.Sprintf("%sprojects/%s/zones/%s/storagePools/%s", transport_tpg.BaseUrl(Product, config), projectID, zone, storagePoolName)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    storagePoolUrl,
		UserAgent: config.UserAgent,
	})
	if err != nil && transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		log.Printf("[DEBUG] Storage pool %q not found, bootstrapping", storagePoolName)

		url := fmt.Sprintf("%sprojects/%s/zones/%s/storagePools", transport_tpg.BaseUrl(Product, config), projectID, zone)
		storagePoolTypeUrl := fmt.Sprintf("/projects/%s/zones/%s/storagePoolTypes/%s", projectID, zone, storagePoolType)

		storagePoolObj := map[string]interface{}{
			"name":                      storagePoolName,
			"poolProvisionedCapacityGb": 10240,
			"poolProvisionedThroughput": 180,
			"storagePoolType":           storagePoolTypeUrl,
			"capacityProvisioningType":  "ADVANCED",
		}

		if storagePoolType == "hyperdisk-balanced" {
			storagePoolObj["poolProvisionedIops"] = 10000
			storagePoolObj["poolProvisionedThroughput"] = 1024
		}

		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "POST",
			Project:   projectID,
			RawURL:    url,
			UserAgent: config.UserAgent,
			Body:      storagePoolObj,
			Timeout:   20 * time.Minute,
		})

		log.Printf("[DEBUG] Response is, %s", res)
		if err != nil {
			t.Fatalf("Error bootstrapping storage pool %s: %s", storagePoolName, err)
		}

		log.Printf("[DEBUG] Waiting for storage pool creation to finish")
		err = ComputeOperationWaitTime(config, res, projectID, "Error bootstrapping storage pool", config.UserAgent, 4*time.Minute)
		if err != nil {
			t.Fatalf("Error bootstrapping test storage pool %s: %s", storagePoolName, err)
		}
	}

	storagePool, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    storagePoolUrl,
		UserAgent: config.UserAgent,
	})

	if storagePool == nil {
		t.Fatalf("Error getting storage pool %s: is nil", storagePoolName)
	}

	if err != nil {
		t.Fatalf("Error getting storage pool %s: %s", storagePoolName, err)
	}

	selfLink, _ := storagePool["selfLink"].(string)
	storagePoolResourceName, err := tpgresource.GetRelativePath(selfLink)

	if err != nil {
		t.Fatal("Failed to extract Storage Pool resource name from URL.")
	}

	return storagePoolResourceName
}

const (
	SharedNetworkEdgeSecurityPolicyPrefix  = "tf-bootstrap-ddos-policy-"
	SharedNetworkEdgeSecurityServicePrefix = "tf-bootstrap-edge-sec-"
)

var bootstrapNetworkEdgeSecurityServiceMu sync.Mutex

// BootstrapNetworkEdgeSecurityService ensures a persistent NetworkEdgeSecurityService
// (and its backing CLOUD_ARMOR_NETWORK DDoS policy in ADVANCED_PREVIEW mode) exists in
// the given region. Only one NetworkEdgeSecurityService can exist per project per region,
// so bootstrapping a shared instance avoids collisions across concurrent test runs.
func BootstrapNetworkEdgeSecurityService(t *testing.T, region string) string {
	policyName := SharedNetworkEdgeSecurityPolicyPrefix + region
	serviceName := SharedNetworkEdgeSecurityServicePrefix + region
	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return serviceName
	}

	projectID := envvar.GetTestProjectFromEnv()
	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	bootstrapNetworkEdgeSecurityServiceMu.Lock()
	defer bootstrapNetworkEdgeSecurityServiceMu.Unlock()

	baseURL := transport_tpg.BaseUrl(Product, config)
	serviceURL := fmt.Sprintf("%sprojects/%s/regions/%s/networkEdgeSecurityServices/%s", baseURL, projectID, region, serviceName)

	log.Printf("[DEBUG] Getting shared network edge security service %q in %q", serviceName, region)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    serviceURL,
		UserAgent: config.UserAgent,
	})
	if err == nil {
		return serviceName
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Error getting shared network edge security service %q: %s", serviceName, err)
	}

	// Ensure backing regional DDoS security policy exists.
	policyURL := fmt.Sprintf("%sprojects/%s/regions/%s/securityPolicies/%s", baseURL, projectID, region, policyName)
	policy, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    policyURL,
		UserAgent: config.UserAgent,
	})
	if err != nil && transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		log.Printf("[DEBUG] DDoS security policy %q not found in %q, bootstrapping", policyName, region)
		createPolicyURL := fmt.Sprintf("%sprojects/%s/regions/%s/securityPolicies", baseURL, projectID, region)
		policyObj := map[string]interface{}{
			"name":        policyName,
			"description": "Bootstrapped regional security policy enabling advanced network DDoS protection for acceptance tests",
			"type":        "CLOUD_ARMOR_NETWORK",
			"ddosProtectionConfig": map[string]interface{}{
				"ddosProtection": "ADVANCED_PREVIEW",
			},
		}
		res, createErr := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "POST",
			Project:   projectID,
			RawURL:    createPolicyURL,
			UserAgent: config.UserAgent,
			Body:      policyObj,
			Timeout:   4 * time.Minute,
		})
		if createErr != nil && !transport_tpg.IsGoogleApiErrorWithCode(createErr, 409) {
			t.Fatalf("Error bootstrapping shared DDoS security policy %q: %s", policyName, createErr)
		}
		if createErr == nil {
			if waitErr := ComputeOperationWaitTime(config, res, projectID, "Error bootstrapping shared DDoS security policy", config.UserAgent, 4*time.Minute); waitErr != nil {
				t.Fatalf("Error waiting for shared DDoS security policy %q: %s", policyName, waitErr)
			}
		}
		err = transport_tpg.Retry(transport_tpg.RetryOptions{
			RetryFunc: func() error {
				var getErr error
				policy, getErr = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
					Config:    config,
					Method:    "GET",
					Project:   projectID,
					RawURL:    policyURL,
					UserAgent: config.UserAgent,
				})
				return getErr
			},
			Timeout:              2 * time.Minute,
			ErrorRetryPredicates: []transport_tpg.RetryErrorPredicateFunc{transport_tpg.IsNotFoundRetryableError("bootstrapped DDoS security policy")},
		})
	}
	if err != nil {
		t.Fatalf("Error getting shared DDoS security policy %q: %s", policyName, err)
	}
	policySelfLink, ok := policy["selfLink"].(string)
	if !ok || policySelfLink == "" {
		t.Fatalf("Error getting selfLink for shared DDoS security policy %q", policyName)
	}

	log.Printf("[DEBUG] Network edge security service %q not found in %q, bootstrapping", serviceName, region)
	createServiceURL := fmt.Sprintf("%sprojects/%s/regions/%s/networkEdgeSecurityServices?networkEdgeSecurityService=%s", baseURL, projectID, region, serviceName)
	serviceObj := map[string]interface{}{
		"name":           serviceName,
		"description":    "Bootstrapped network edge security service for acceptance tests",
		"securityPolicy": policySelfLink,
	}
	res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   projectID,
		RawURL:    createServiceURL,
		UserAgent: config.UserAgent,
		Body:      serviceObj,
		Timeout:   4 * time.Minute,
	})
	if err != nil {
		isSingletonRace := transport_tpg.IsGoogleApiErrorWithCode(err, 409) ||
			(transport_tpg.IsGoogleApiErrorWithCode(err, 400) && strings.Contains(err.Error(), "already has a Network Edge Security Service"))
		if !isSingletonRace {
			t.Fatalf("Error bootstrapping shared network edge security service %q: %s", serviceName, err)
		}
		log.Printf("[DEBUG] Network edge security service creation in %q raced with concurrent run; waiting for %q", region, serviceName)
		waitErr := transport_tpg.Retry(transport_tpg.RetryOptions{
			RetryFunc: func() error {
				_, getErr := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
					Config:    config,
					Method:    "GET",
					Project:   projectID,
					RawURL:    serviceURL,
					UserAgent: config.UserAgent,
				})
				return getErr
			},
			Timeout:              2 * time.Minute,
			ErrorRetryPredicates: []transport_tpg.RetryErrorPredicateFunc{transport_tpg.IsNotFoundRetryableError("bootstrapped network edge security service")},
		})
		if waitErr != nil {
			t.Fatalf("Error bootstrapping shared network edge security service %q (initial create error: %v): %s", serviceName, err, waitErr)
		}
	} else {
		if waitErr := ComputeOperationWaitTime(config, res, projectID, "Error bootstrapping shared network edge security service", config.UserAgent, 4*time.Minute); waitErr != nil {
			t.Fatalf("Error waiting for shared network edge security service %q: %s", serviceName, waitErr)
		}
	}

	service, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    serviceURL,
		UserAgent: config.UserAgent,
	})
	if err != nil {
		t.Fatalf("Error getting shared network edge security service %q: %s", serviceName, err)
	}
	if service == nil {
		t.Fatalf("Error getting shared network edge security service %q: is nil", serviceName)
	}
	return service["name"].(string)
}
