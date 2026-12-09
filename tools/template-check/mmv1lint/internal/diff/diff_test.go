package diff

import (
	"strings"
	"testing"
)

func TestParseUnifiedDiff(t *testing.T) {
	raw := `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
index 1111111..2222222 100644
--- a/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -1,3 +1,3 @@
 name: Bar
-old: 1
+new: 2
 tail: true
`
	files, err := ParseUnifiedDiff(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff error: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("got %d files, want 1", len(files))
	}
	if files[0].Path != "mmv1/products/foo/Bar.yaml" {
		t.Errorf("Path = %q, want mmv1/products/foo/Bar.yaml", files[0].Path)
	}
	if len(files[0].Hunks) != 1 || len(files[0].Hunks[0].Lines) != 3 {
		t.Fatalf("got %+v, want 1 hunk with 3 post-change lines", files[0].Hunks)
	}
	if files[0].Hunks[0].Lines[0].Added || !files[0].Hunks[0].Lines[1].Added || files[0].Hunks[0].Lines[2].Added {
		t.Errorf("unexpected Added flags: %+v", files[0].Hunks[0].Lines)
	}
}
