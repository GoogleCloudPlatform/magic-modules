package rules

import "testing"

func TestCheckTemplates(t *testing.T) {
	tests := []struct {
		name      string
		diff      string
		wantRules []string
	}{
		{
			name: "package declaration in constants fragment fails",
			diff: `diff --git a/mmv1/templates/terraform/constants/network_services_mesh.go.tmpl b/mmv1/templates/terraform/constants/network_services_mesh.go.tmpl
+++ b/mmv1/templates/terraform/constants/network_services_mesh.go.tmpl
@@ -0,0 +1,5 @@
+package networkservices
+
+func myDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
+	return old == new
+}
`,
			wantRules: []string{"fragment-package-decl"},
		},
		{
			name: "duplicate constant func redeclared in handwritten test fails",
			diff: `diff --git a/mmv1/templates/terraform/constants/network_services_mesh.go.tmpl b/mmv1/templates/terraform/constants/network_services_mesh.go.tmpl
+++ b/mmv1/templates/terraform/constants/network_services_mesh.go.tmpl
@@ -0,0 +1,3 @@
+func myDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
+	return old == new
+}
diff --git a/mmv1/third_party/terraform/services/networkservices/mesh_test.go b/mmv1/third_party/terraform/services/networkservices/mesh_test.go
+++ b/mmv1/third_party/terraform/services/networkservices/mesh_test.go
@@ -0,0 +1,6 @@
+func myDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
+	return old == new
+}
+func TestMyDiffSuppress(t *testing.T) {
+	_ = myDiffSuppress("k", "a", "a", nil)
+}
`,
			wantRules: []string{"duplicate-constant-func"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertRules(t, CheckTemplates, tc.diff, tc.wantRules)
		})
	}
}
