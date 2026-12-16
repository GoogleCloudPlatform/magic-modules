package documentai_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/documentai"
)

func TestAccDocumentAIProcessor_outputFields(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDocumentAIProcessorDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDocumentAIProcessor_outputFields(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_document_ai_processor.processor", "state", "ENABLED"),
					resource.TestCheckResourceAttrSet("google_document_ai_processor.processor", "create_time"),
					resource.TestCheckResourceAttrSet("google_document_ai_processor.processor", "process_endpoint"),
					resource.TestCheckResourceAttrSet("google_document_ai_processor.processor", "processor_version_aliases.0.alias"),
					resource.TestCheckResourceAttrSet("google_document_ai_processor.processor", "processor_version_aliases.0.processor_version"),
				),
			},
			{
				ResourceName:            "google_document_ai_processor.processor",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
		},
	})
}

func testAccDocumentAIProcessor_outputFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_document_ai_processor" "processor" {
  location     = "us"
  display_name = "tf-test-processor%{random_suffix}"
  type         = "OCR_PROCESSOR"
}
`, context)
}
