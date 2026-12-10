package rules

import "testing"

func TestCheckGoTests(t *testing.T) {
	tests := []struct {
		name      string
		diff      string
		wantRules []string
	}{
		{
			name: "unjustified bare t.Skip, t.SkipNow, and SkipIfVcr fail",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
@@ -30,2 +30,6 @@
+		t.Skip()
+		t.SkipNow()
+		acctest.SkipIfVcr(t)
`,
			wantRules: []string{"unjustified-skip", "unjustified-skip", "unjustified-skip"},
		},
		{
			name: "t.Skip with reason string, justified SkipIfVcr, and routine ImportStateVerifyIgnore pass",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
@@ -30,2 +30,7 @@
+		t.Skip("Data Catalog has been deprecated and shut down")
+		t.Skipf("unsupported in %s", env)
+		// Requires real org billing account unavailable in VCR
+		acctest.SkipIfVcr(t)
+		ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
`,
			wantRules: nil,
		},
		{
			name: "time.Sleep in handwritten service test fails",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
@@ -30,2 +30,4 @@
+		time.Sleep(10 * time.Second)
`,
			wantRules: []string{"time-sleep-in-test"},
		},
		{
			name: "acctest.Sleep and time.Sleep in comment pass",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
@@ -30,2 +30,5 @@
+		// Prefer acctest.Sleep over time.Sleep(10 * time.Second)
+		acctest.Sleep(10 * time.Second) // avoids time.Sleep(10 * time.Second)
`,
			wantRules: nil,
		},
		{
			name: "non-template test file referencing google-beta fails",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
@@ -1,2 +1,5 @@
+func TestAccFooBar_beta(t *testing.T) {
+	acctest.VcrTest(t, resource.TestCase{
+		ProtoV5ProviderBetaFactories: acctest.ProtoV5ProviderBetaFactories(t),
+	})
+}
`,
			wantRules: []string{"unguarded-beta-test"},
		},
		{
			name: "template test file referencing google-beta passes",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go.tmpl b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go.tmpl
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go.tmpl
@@ -1,2 +1,5 @@
+func TestAccFooBar_beta(t *testing.T) {
+	acctest.VcrTest(t, resource.TestCase{
+		ProtoV5ProviderBetaFactories: acctest.ProtoV5ProviderBetaFactories(t),
+	})
+}
`,
			wantRules: nil,
		},
		{
			name: "misnamed acceptance and unit tests fail",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
@@ -1,2 +1,12 @@
+func TestFooBar_basic(t *testing.T) {
+	acctest.VcrTest(t, resource.TestCase{})
+}
+
+func TestAccFooBar_diffSuppress(t *testing.T) {
+	if got := mySuppress("a", "b"); !got {
+		t.Fatal("expected true")
+	}
+}
`,
			wantRules: []string{"test-func-naming", "test-func-naming"},
		},
		{
			name: "renamed TestAcc func with incomplete diff hunk does not false-positive",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
@@ -10,5 +10,5 @@
-func TestAccFooBar_old(t *testing.T) {
+func TestAccFooBar_basic(t *testing.T) {
 	t.Parallel()
 	context := map[string]interface{}{
 		"project": "my-proj",
 	}
`,
			wantRules: nil,
		},
		{
			name: "properly named unit and acceptance tests pass",
			diff: `diff --git a/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
+++ b/mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go
@@ -1,2 +1,12 @@
+func TestAccFooBar_basic(t *testing.T) {
+	acctest.VcrTest(t, resource.TestCase{})
+}
+
+func TestFooBar_diffSuppress(t *testing.T) {
+	if got := mySuppress("a", "b"); !got {
+		t.Fatal("expected true")
+	}
+}
`,
			wantRules: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertRules(t, CheckGoTests, tc.diff, tc.wantRules)
		})
	}
}
