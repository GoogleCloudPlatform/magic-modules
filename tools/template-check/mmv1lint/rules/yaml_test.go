package rules

import "testing"

func TestCheckProductYAML(t *testing.T) {
	tests := []struct {
		name      string
		diff      string
		wantRules []string
	}{
		{
			name: "unjustified skip_vcr and exclude_test fail",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -10,3 +10,6 @@
 samples:
   - name: 'bar_basic'
+    skip_vcr: true
+  - name: 'bar_doc_only'
+    exclude_test: true
`,
			wantRules: []string{"unjustified-skip", "unjustified-skip"},
		},
		{
			name: "justified skip_vcr and routine ignore_read pass",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -10,3 +10,6 @@
 properties:
   - name: 'tags'
+    ignore_read: true
 samples:
   - name: 'bar_basic'
+    skip_vcr: true # external provider bypasses VCR transport
`,
			wantRules: nil,
		},
		{
			name: "unspecified enum value fails",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -20,2 +20,5 @@
     enum_values:
+      - 'MODE_UNSPECIFIED'
+      - 'ACTIVE'
`,
			wantRules: []string{"unspecified-enum"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertRules(t, CheckProductYAML, tc.diff, tc.wantRules)
		})
	}
}
