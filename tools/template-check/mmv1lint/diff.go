package mmv1lint

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var hunkHeaderRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// Line is a context or added line in the post-change file of a unified diff hunk.
type Line struct {
	Number int // 1-based line number in the post-change file (0 if unknown)
	Added  bool
	Text   string
}

// Hunk holds the post-change lines of one unified diff hunk.
type Hunk struct {
	Lines []Line
}

// FileDiff holds all parsed hunks for a single file in a unified diff.
type FileDiff struct {
	Path  string
	Hunks []Hunk
}

// ParseUnifiedDiff parses a unified diff into per-file hunks containing context
// and added lines (deleted lines and deleted files are omitted).
func ParseUnifiedDiff(r io.Reader) ([]FileDiff, error) {
	var files []FileDiff
	var curFile *FileDiff
	var curHunk *Hunk
	nextLineNum := 0

	flushHunk := func() {
		if curFile != nil && curHunk != nil && len(curHunk.Lines) > 0 {
			curFile.Hunks = append(curFile.Hunks, *curHunk)
		}
		curHunk = nil
		nextLineNum = 0
	}
	flushFile := func() {
		flushHunk()
		if curFile != nil && curFile.Path != "" {
			files = append(files, *curFile)
		}
		curFile = nil
	}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "diff --git ") {
			flushFile()
			path := ""
			parts := strings.Fields(line)
			if len(parts) >= 4 && strings.HasPrefix(parts[3], "b/") {
				path = strings.TrimPrefix(parts[3], "b/")
			}
			curFile = &FileDiff{Path: path}
			continue
		}

		if curHunk == nil {
			if line == "+++ /dev/null" {
				curFile = nil
				continue
			}
			if strings.HasPrefix(line, "+++ b/") {
				path := strings.TrimPrefix(line, "+++ b/")
				if curFile == nil {
					curFile = &FileDiff{Path: path}
				} else {
					curFile.Path = path
				}
				continue
			}
			if strings.HasPrefix(line, "@@ ") {
				if curFile != nil {
					curHunk = &Hunk{}
					nextLineNum = parseHunkNewStart(line)
				}
				continue
			}
			continue
		}

		if strings.HasPrefix(line, "@@ ") {
			flushHunk()
			if curFile != nil {
				curHunk = &Hunk{}
				nextLineNum = parseHunkNewStart(line)
			}
			continue
		}

		if strings.HasPrefix(line, "+") || strings.HasPrefix(line, " ") {
			lineNum := nextLineNum
			if nextLineNum > 0 {
				nextLineNum++
			}
			curHunk.Lines = append(curHunk.Lines, Line{
				Number: lineNum,
				Added:  strings.HasPrefix(line, "+"),
				Text:   line[1:],
			})
			continue
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading diff: %w", err)
	}

	flushFile()
	return files, nil
}

func parseHunkNewStart(line string) int {
	m := hunkHeaderRe.FindStringSubmatch(line)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}
