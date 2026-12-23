package fwprovider_test

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
)

func TestMain(m *testing.M) {
	os.Exit(acctest.RunPackageTestMain(m, "fwprovider"))
}
