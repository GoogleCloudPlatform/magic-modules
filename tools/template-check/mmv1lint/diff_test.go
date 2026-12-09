package mmv1lint

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseUnifiedDiff(t *testing.T) {
	raw := `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
index 1111111..2222222 100644
--- a/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -10,3 +12,4 @@
 name: Bar
-old: 1
+new: 2
++++ b/literal_in_file
 tail: true
`
	files, err := ParseUnifiedDiff(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff error: %v", err)
	}

	want := []FileDiff{
		{
			Path: "mmv1/products/foo/Bar.yaml",
			Hunks: []Hunk{
				{
					Lines: []Line{
						{Number: 12, Added: false, Text: "name: Bar"},
						{Number: 13, Added: true, Text: "new: 2"},
						{Number: 14, Added: true, Text: "+++ b/literal_in_file"},
						{Number: 15, Added: false, Text: "tail: true"},
					},
				},
			},
		},
	}
	if diff := cmp.Diff(want, files); diff != "" {
		t.Errorf("ParseUnifiedDiff mismatch (-want +got):\n%s", diff)
	}
}

func TestParseUnifiedDiff_SkipsDeletedFiles(t *testing.T) {
	raw := `diff --git a/mmv1/products/foo/Old.yaml b/mmv1/products/foo/Old.yaml
deleted file mode 100644
index 1111111..0000000
--- a/mmv1/products/foo/Old.yaml
+++ /dev/null
@@ -1,2 +0,0 @@
-name: Old
-skip_vcr: true
diff --git a/mmv1/products/foo/New.yaml b/mmv1/products/foo/New.yaml
new file mode 100644
index 0000000..2222222
--- /dev/null
+++ b/mmv1/products/foo/New.yaml
@@ -0,0 +1,2 @@
+name: New
+description: hello
`
	files, err := ParseUnifiedDiff(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff error: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("got %d files (%+v), want 1 (deleted file skipped)", len(files), files)
	}
	if files[0].Path != "mmv1/products/foo/New.yaml" {
		t.Errorf("Path = %q, want mmv1/products/foo/New.yaml", files[0].Path)
	}
	if len(files[0].Hunks) != 1 || len(files[0].Hunks[0].Lines) != 2 {
		t.Fatalf("unexpected hunks: %+v", files[0].Hunks)
	}
	if files[0].Hunks[0].Lines[0].Number != 1 || files[0].Hunks[0].Lines[1].Number != 2 {
		t.Errorf("unexpected line numbers: %+v", files[0].Hunks[0].Lines)
	}
}

func TestParseUnifiedDiff_MultipleHunksAndNoNewline(t *testing.T) {
	raw := `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -5 +5 @@
-old
+new
@@ -20,2 +20,3 @@ func Foo() {
 ctx1
+added
\ No newline at end of file
 ctx2
`
	files, err := ParseUnifiedDiff(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff error: %v", err)
	}
	if len(files) != 1 || len(files[0].Hunks) != 2 {
		t.Fatalf("got %+v, want 1 file with 2 hunks", files)
	}
	if got := files[0].Hunks[0].Lines[0].Number; got != 5 {
		t.Errorf("hunk 0 line 0 number = %d, want 5", got)
	}
	wantNums := []int{20, 21, 22}
	for i, want := range wantNums {
		if got := files[0].Hunks[1].Lines[i].Number; got != want {
			t.Errorf("hunk 1 line %d number = %d, want %d", i, got, want)
		}
	}
}

func TestParseUnifiedDiff_DeletedDoubleDashDoesNotFlushHunk(t *testing.T) {
	raw := `diff --git a/a.yaml b/a.yaml
--- a/a.yaml
+++ b/a.yaml
@@ -1,4 +1,3 @@
 first
--- a/foo
--- /dev/null
+added_after_dashes
 last
`
	files, err := ParseUnifiedDiff(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff error: %v", err)
	}
	want := []FileDiff{
		{
			Path: "a.yaml",
			Hunks: []Hunk{
				{
					Lines: []Line{
						{Number: 1, Added: false, Text: "first"},
						{Number: 2, Added: true, Text: "added_after_dashes"},
						{Number: 3, Added: false, Text: "last"},
					},
				},
			},
		},
	}
	if diff := cmp.Diff(want, files); diff != "" {
		t.Errorf("ParseUnifiedDiff mismatch (-want +got):\n%s", diff)
	}
}
