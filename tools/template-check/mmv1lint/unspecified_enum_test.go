package mmv1lint

import (
	"testing"
	"testing/fstest"
)

func TestUnspecifiedEnum(t *testing.T) {
	tests := []struct {
		name      string
		diff      string
		repoFS    fstest.MapFS
		wantRules []string
		wantLines []int
	}{
		{
			name: "list item and inline *_UNSPECIFIED in enum_values fail",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -20,2 +20,7 @@
     enum_values:
+      - 'MODE_UNSPECIFIED'
+      - 'ACTIVE'
+    enum_values: ['STATE_UNSPECIFIED', 'READY']
+    enum_values:
+    - FOO_UNSPECIFIED
`,
			wantRules: []string{"unspecified-enum", "unspecified-enum", "unspecified-enum"},
			wantLines: []int{21, 23, 25},
		},
		{
			name: "bare UNSPECIFIED and comments pass",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -20,2 +20,6 @@
     enum_values:
+      - 'UNSPECIFIED'
+      - 'ACTIVE' # omits MODE_UNSPECIFIED
+    enum_values: ['ACTIVE'] # omits MODE_UNSPECIFIED
`,
			wantRules: nil,
		},
		{
			name: "bullet inside description block does not false-positive",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -10,2 +10,6 @@
     description: |
       Supported values:
+      - MODE_UNSPECIFIED
+      - ACTIVE
`,
			wantRules: nil,
		},
		{
			name: "bullet far down inside description block does not false-positive with repoFS",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -7,0 +8,1 @@
+      - MODE_UNSPECIFIED
`,
			repoFS: fstest.MapFS{
				"mmv1/products/foo/Bar.yaml": {Data: []byte(
					"properties:\n" +
						"  - name: mode\n" +
						"    description: |\n" +
						"      - ONE\n" +
						"      - TWO\n" +
						"      - THREE\n" +
						"      - FOUR\n" +
						"      - MODE_UNSPECIFIED\n",
				)},
			},
			wantRules: nil,
		},
		{
			name: "enum item far below enum_values header caught via repoFS",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -7,0 +8,1 @@
+      - MODE_UNSPECIFIED
`,
			repoFS: fstest.MapFS{
				"mmv1/products/foo/Bar.yaml": {Data: []byte(
					"properties:\n" +
						"  - name: mode\n" +
						"    enum_values:\n" +
						"      - ONE\n" +
						"      - TWO\n" +
						"      - THREE\n" +
						"      - FOUR\n" +
						"      - MODE_UNSPECIFIED\n",
				)},
			},
			wantRules: []string{"unspecified-enum"},
			wantLines: []int{8},
		},
		{
			name: "truncated diff hunk without repoFS still catches sibling enum addition",
			diff: `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -30,3 +30,4 @@
       - 'ONE'
       - 'TWO'
       - 'THREE'
+      - 'MODE_UNSPECIFIED'
`,
			wantRules: []string{"unspecified-enum"},
			wantLines: []int{33},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []Finding
			if tc.repoFS != nil {
				got = assertRuleFindings(t, unspecifiedEnumRule, tc.diff, tc.repoFS, tc.wantRules)
			} else {
				got = assertRuleFindings(t, unspecifiedEnumRule, tc.diff, nil, tc.wantRules)
			}
			for i, wantLine := range tc.wantLines {
				if got[i].LineNum != wantLine {
					t.Errorf("finding[%d].LineNum = %d, want %d", i, got[i].LineNum, wantLine)
				}
			}
		})
	}
}
