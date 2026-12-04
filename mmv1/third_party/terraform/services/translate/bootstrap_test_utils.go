package translate

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

var bootstrapTranslateGlossaryMu sync.Mutex

// BootstrapTranslateGlossary returns the ID of a shared Cloud Translation
// glossary ("pair" or "set") in the test project, creating it if it does not
// exist.
func BootstrapTranslateGlossary(t *testing.T, glossaryType string) string {
	t.Helper()

	var glossaryId, objectName, content string
	switch glossaryType {
	case "pair":
		glossaryId = "tf-bootstrap-glossary-pair"
		objectName = "translate-bootstrap/pair.tsv"
		content = "hello\thola\n"
	case "set":
		glossaryId = "tf-bootstrap-glossary-set-v2"
		objectName = "translate-bootstrap/set-v2.csv"
		content = "en,es,fr\nhello,hola,bonjour\n"
	default:
		t.Fatalf("unsupported glossaryType %q: expected \"pair\" or \"set\"", glossaryType)
	}

	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return glossaryId
	}

	bootstrapTranslateGlossaryMu.Lock()
	defer bootstrapTranslateGlossaryMu.Unlock()

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return glossaryId
	}
	config.UserProjectOverride = true
	project := envvar.GetTestProjectFromEnv()
	glossaryURL := fmt.Sprintf("https://translate.googleapis.com/v3/projects/%s/locations/us-central1/glossaries/%s", project, glossaryId)

	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    glossaryURL,
		UserAgent: config.UserAgent,
	})
	if err == nil {
		return glossaryId
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("error checking for bootstrap glossary %s: %v", glossaryId, err)
	}

	bucketName := fmt.Sprintf("%s-tf-translate-bootstrap", project)
	_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    fmt.Sprintf("https://storage.googleapis.com/storage/v1/b?project=%s", project),
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"name":     bucketName,
			"location": "US",
		},
	})
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("error creating bootstrap GCS bucket %s: %v", bucketName, err)
		}
		// If another process is creating the bucket concurrently, wait for it to become readable.
		bucketURL := fmt.Sprintf("https://storage.googleapis.com/storage/v1/b/%s", bucketName)
		bucketReady := false
		for i := 0; i < 15; i++ {
			_, getErr := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "GET",
				Project:   project,
				RawURL:    bucketURL,
				UserAgent: config.UserAgent,
			})
			if getErr == nil {
				bucketReady = true
				break
			}
			if !transport_tpg.IsGoogleApiErrorWithCode(getErr, 404) {
				t.Fatalf("error waiting for bootstrap GCS bucket %s: %v", bucketName, getErr)
			}
			time.Sleep(1 * time.Second)
		}
		if !bucketReady {
			t.Fatalf("timed out waiting for bootstrap GCS bucket %s to become readable", bucketName)
		}
	}

	uploadURL := fmt.Sprintf("https://storage.googleapis.com/upload/storage/v1/b/%s/o?uploadType=media&name=%s", bucketName, objectName)
	_, err = transport_tpg.SendRequestRawBodyWithTimeout(config, "POST", project, uploadURL, config.UserAgent, strings.NewReader(content), "text/plain", 0)
	if err != nil {
		t.Fatalf("error uploading bootstrap glossary file to GCS: %v", err)
	}

	body := map[string]interface{}{
		"name": fmt.Sprintf("projects/%s/locations/us-central1/glossaries/%s", project, glossaryId),
		"inputConfig": map[string]interface{}{
			"gcsSource": map[string]interface{}{
				"inputUri": fmt.Sprintf("gs://%s/%s", bucketName, objectName),
			},
		},
	}
	if glossaryType == "pair" {
		body["languagePair"] = map[string]interface{}{
			"sourceLanguageCode": "en",
			"targetLanguageCode": "es",
		}
	} else {
		body["languageCodesSet"] = map[string]interface{}{
			"languageCodes": []string{"en", "es", "fr"},
		}
	}

	opRes, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    fmt.Sprintf("https://translate.googleapis.com/v3/projects/%s/locations/us-central1/glossaries", project),
		UserAgent: config.UserAgent,
		Body:      body,
	})
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("error bootstrapping glossary %s: %v", glossaryId, err)
		}
		// Another parallel test is creating it concurrently; wait for it to become readable.
		for i := 0; i < 30; i++ {
			time.Sleep(2 * time.Second)
			_, getErr := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "GET",
				Project:   project,
				RawURL:    glossaryURL,
				UserAgent: config.UserAgent,
			})
			if getErr == nil {
				return glossaryId
			}
			if !transport_tpg.IsGoogleApiErrorWithCode(getErr, 404) {
				t.Fatalf("error waiting for bootstrap glossary %s: %v", glossaryId, getErr)
			}
		}
		t.Fatalf("timed out waiting for concurrently created bootstrap glossary %s: %v", glossaryId, err)
	}

	opName, _ := opRes["name"].(string)
	if opName == "" {
		t.Fatalf("error bootstrapping glossary %s: create operation returned empty name", glossaryId)
	}
	opURL := fmt.Sprintf("https://translate.googleapis.com/v3/%s", opName)
	opDone := false
	for i := 0; i < 60; i++ {
		time.Sleep(2 * time.Second)
		pollRes, pollErr := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   project,
			RawURL:    opURL,
			UserAgent: config.UserAgent,
		})
		if pollErr != nil {
			t.Fatalf("error polling bootstrap glossary %s operation %s: %v", glossaryId, opName, pollErr)
		}
		if done, _ := pollRes["done"].(bool); done {
			if opErr, hasErr := pollRes["error"]; hasErr && opErr != nil {
				t.Fatalf("error bootstrapping glossary %s: operation %s failed: %v", glossaryId, opName, opErr)
			}
			opDone = true
			break
		}
	}
	if !opDone {
		t.Fatalf("timed out waiting for bootstrap glossary %s operation %s to complete", glossaryId, opName)
	}

	return glossaryId
}
