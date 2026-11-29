package commit

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/chrisatdev/gf/internal/changes"
)

// CommitMessage holds the parsed parts of a conventional commit.
type CommitMessage struct {
	Type        string
	Scope       string
	Description string
	Body        []string
	Breaking    bool
}

// String formats the commit message in Conventional Commits style.
// Header: type(scope): description
// Body separated by a blank line when present.
func (m CommitMessage) String() string {
	var header string
	if m.Scope != "" {
		header = fmt.Sprintf("%s(%s): %s", m.Type, m.Scope, m.Description)
	} else {
		header = fmt.Sprintf("%s: %s", m.Type, m.Description)
	}
	if len(m.Body) == 0 {
		return header
	}
	return header + "\n\n" + strings.Join(m.Body, "\n")
}

// Infer builds a CommitMessage from a branch name and the staged changes.
func Infer(branch string, files []changes.File) CommitMessage {
	return CommitMessage{
		Type:        InferType(branch, files),
		Scope:       InferScope(branch),
		Description: inferDescription(files),
		Body:        BuildBody(files),
	}
}

// InferType returns the conventional commit type.
// Priority: docs-only > test-only > branch prefix > chore fallback.
func InferType(branch string, files []changes.File) string {
	if allMatch(files, isDocFile) {
		return "docs"
	}
	if allMatch(files, isTestFile) {
		return "test"
	}
	for _, p := range branchPrefixes {
		if strings.HasPrefix(branch, p.prefix) {
			return p.typ
		}
	}
	return "chore"
}

// InferScope extracts the scope from the branch name: the part after the first
// '/', truncated to 30 characters. Returns an empty string if no slash is present.
func InferScope(branch string) string {
	idx := strings.Index(branch, "/")
	if idx < 0 {
		return ""
	}
	scope := branch[idx+1:]
	if len(scope) > 30 {
		scope = scope[:30]
	}
	return scope
}

// BuildBody renders one Markdown list item per changed file so the body keeps
// its line breaks when rendered by GitLab/GitHub:
//
//   - modify: internal/push/push.go (+10 -2)
//   - rename: old.go -> new.go (+0 -0)
func BuildBody(files []changes.File) []string {
	lines := make([]string, 0, len(files))
	for _, label := range changes.Labels(files) {
		lines = append(lines, "- "+label)
	}
	return lines
}

// --- internal helpers ---

var branchPrefixes = []struct {
	prefix string
	typ    string
}{
	{"feat/", "feat"},
	{"bug/", "fix"},
	{"fix/", "fix"},
	{"iss/", "fix"},
	{"task/", "chore"},
}

// isDocFile reports whether path is a documentation file.
// Executable extensions (.sh, .go, etc.) are never treated as docs even when
// the filename starts with README or CHANGELOG.
func isDocFile(path string) bool {
	base := filepath.Base(path)
	dir := filepath.Dir(path)
	ext := strings.ToLower(filepath.Ext(base))

	// Explicit doc extensions.
	switch ext {
	case ".md", ".rst", ".txt", ".adoc":
		return true
	}

	// Explicit non-doc extensions always win.
	switch ext {
	case ".sh", ".bash", ".py", ".go", ".js", ".ts", ".rb",
		".java", ".c", ".cpp", ".h", ".cs", ".php", ".swift":
		return false
	}

	// README / CHANGELOG without an extension.
	if ext == "" {
		upper := strings.ToUpper(base)
		if upper == "README" || upper == "CHANGELOG" {
			return true
		}
	}

	// Files inside a docs/ directory (any extension not blocked above).
	if dir == "docs" || strings.HasPrefix(dir, "docs/") {
		return true
	}

	return false
}

// isTestFile reports whether path is a Go test file.
func isTestFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasSuffix(base, "_test.go") || strings.HasPrefix(base, "test_")
}

// allMatch reports whether files is non-empty and every path satisfies pred.
func allMatch(files []changes.File, pred func(string) bool) bool {
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		if !pred(f.Path) {
			return false
		}
	}
	return true
}

// maxDescriptionLen keeps the commit header readable.
const maxDescriptionLen = 50

// inferDescription builds a short human-readable description naming the files:
//
//	1 file   → "add <base>", "remove <base>", "rename <base>" or "update <base>"
//	2 files  → "update a.go and b.go"
//	3 files  → "update a.go, b.go and c.go"
//	N files  → "update a.go, b.go and N-2 more files"
//
// Falls back to "update N files" when the names would make it too long.
func inferDescription(files []changes.File) string {
	switch len(files) {
	case 0:
		return "update files"
	case 1:
		base := filepath.Base(files[0].Path)
		switch files[0].Status {
		case 'A':
			return "add " + base
		case 'D':
			return "remove " + base
		case 'R':
			return "rename " + base
		default:
			return "update " + base
		}
	}

	names := make([]string, len(files))
	for i, f := range files {
		names[i] = filepath.Base(f.Path)
	}
	var desc string
	switch {
	case len(names) == 2:
		desc = "update " + names[0] + " and " + names[1]
	case len(names) == 3:
		desc = "update " + names[0] + ", " + names[1] + " and " + names[2]
	default:
		desc = fmt.Sprintf("update %s, %s and %d more files", names[0], names[1], len(names)-2)
	}
	if len(desc) > maxDescriptionLen {
		return fmt.Sprintf("update %d files", len(files))
	}
	return desc
}
