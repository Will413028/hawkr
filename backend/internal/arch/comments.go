package arch

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var allowedCommentPrefixes = []string{"//go:", "//nolint", "//lint:", "//export ", "//line ", "// +build", "// @"}

var skippedCommentDirs = []string{".git", ".worktrees", "node_modules", "vendor", "testdata", "templates"}

func CommentAllowed(text string) bool {
	for _, p := range allowedCommentPrefixes {
		if strings.HasPrefix(text, p) {
			return true
		}
	}
	return false
}

func generatedHeader(src []byte) bool {
	for line := range strings.Lines(string(src)) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "//") {
			return false
		}
		if strings.HasPrefix(line, "// Code generated ") && strings.HasSuffix(line, "DO NOT EDIT.") {
			return true
		}
	}
	return false
}

func FileComments(path string, src []byte) ([]string, error) {
	if generatedHeader(src) {
		return nil, nil
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, g := range f.Comments {
		for _, c := range g.List {
			if !CommentAllowed(c.Text) {
				found = append(found, fmt.Sprintf("%s: %s", fset.Position(c.Pos()), c.Text))
			}
		}
	}
	return found, nil
}

func TreeComments(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && slices.Contains(skippedCommentDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		check := FileComments
		switch {
		case strings.HasSuffix(path, ".go"):
		case strings.HasSuffix(path, ".sql"):
			check = SQLComments
		default:
			return nil
		}
		src, err := os.ReadFile(path) //nolint:gosec // 路徑由 WalkDir 走訪 repo 內的目錄產生
		if err != nil {
			return err
		}
		more, err := check(path, src)
		found = append(found, more...)
		return err
	})
	return found, err
}

var sqlcDirective = regexp.MustCompile(`^\s*-- name: `)

func SQLComments(path string, src []byte) ([]string, error) {
	s := string(src)
	var found []string
	line := func(i int) int { return strings.Count(s[:i], "\n") + 1 }
	var scan func(from, to int) error
	scan = func(from, to int) error {
		i := from
		for i < to {
			switch {
			case strings.HasPrefix(s[i:to], "--"):
				end := strings.IndexByte(s[i:to], '\n')
				if end < 0 {
					end = to - i
				}
				start := strings.LastIndexByte(s[:i], '\n') + 1
				if !sqlcDirective.MatchString(s[start : i+end]) {
					found = append(found, fmt.Sprintf("%s:%d: %s", path, line(i), s[i:i+end]))
				}
				i += end
			case strings.HasPrefix(s[i:to], "/*"):
				found = append(found, fmt.Sprintf("%s:%d: /*", path, line(i)))
				depth, j := 1, i+2
				for j < to && depth > 0 {
					switch {
					case strings.HasPrefix(s[j:to], "/*"):
						depth, j = depth+1, j+2
					case strings.HasPrefix(s[j:to], "*/"):
						depth, j = depth-1, j+2
					default:
						j++
					}
				}
				i = j
			case s[i] == '\'' || s[i] == '"':
				i = min(skipQuoted(s[:to], i), to)
			case s[i] == '$':
				tag := dollarTag.FindString(s[i:to])
				if tag == "" {
					i++
					continue
				}
				end := strings.Index(s[i+len(tag):to], tag)
				if end < 0 {
					return fmt.Errorf("%s:%d: 沒有結束的 %s", path, line(i), tag)
				}
				if err := scan(i+len(tag), i+len(tag)+end); err != nil {
					return err
				}
				i += len(tag) + end + len(tag)
			default:
				i++
			}
		}
		return nil
	}
	return found, scan(0, len(s))
}
