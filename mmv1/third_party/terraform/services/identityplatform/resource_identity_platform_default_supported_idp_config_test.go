package identityplatform_test

import (
	"path/filepath"
	"testing"
)

// testAccIdentityPlatformCertManagerFixturesDir resolves the shared private key
// fixtures under certificatemanager to an absolute path, since
// terraform-plugin-testing copies only the current package directory into its
// temporary working directory.
func testAccIdentityPlatformCertManagerFixturesDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../certificatemanager/test-fixtures")
	if err != nil {
		t.Fatalf("error resolving test-fixtures path: %s", err)
	}
	return filepath.ToSlash(dir)
}
