package commit_test

import (
	"strings"
	"testing"

	"github.com/chrisatdev/gf/internal/changes"
	"github.com/chrisatdev/gf/internal/commit"
)

// fc builds a changes.File: fc('M', "a.go", 3, 1).
func fc(status byte, path string, added, deleted int) changes.File {
	return changes.File{Status: status, Path: path, Added: added, Deleted: deleted}
}

func paths(status byte, ps ...string) []changes.File {
	out := make([]changes.File, len(ps))
	for i, p := range ps {
		out[i] = fc(status, p, 1, 0)
	}
	return out
}

// --- InferType ---

func TestInferType(t *testing.T) {
	mixed := paths('M', "internal/auth/auth.go", "internal/user/user.go")
	docOnly := paths('M', "README.md", "docs/guide.md")
	testOnly := paths('A', "internal/auth/auth_test.go", "internal/user/user_test.go")

	cases := []struct {
		name   string
		branch string
		files  []changes.File
		want   string
	}{
		{"feat branch mixed", "feat/user-auth", mixed, "feat"},
		{"bug branch mixed", "bug/login-crash", mixed, "fix"},
		{"fix branch mixed", "fix/null-ptr", mixed, "fix"},
		{"iss branch mixed", "iss/42-timeout", mixed, "fix"},
		{"task branch mixed", "task/cleanup", mixed, "chore"},
		{"no prefix fallback", "hotfix-branch", mixed, "chore"},
		{"docs-only overrides feat", "feat/update-docs", docOnly, "docs"},
		{"docs-only overrides task", "task/readme", docOnly, "docs"},
		{"test-only overrides chore", "task/add-tests", testOnly, "test"},
		{"test-only overrides feat", "feat/auth", testOnly, "test"},
		{"no files uses branch", "feat/auth", nil, "feat"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := commit.InferType(tc.branch, tc.files)
			if got != tc.want {
				t.Errorf("InferType(%q, ...) = %q, want %q", tc.branch, got, tc.want)
			}
		})
	}
}

// --- InferScope ---

func TestInferScope(t *testing.T) {
	cases := []struct {
		name   string
		branch string
		want   string
	}{
		{"feat with scope", "feat/user-auth", "user-auth"},
		{"bug with scope", "bug/login-crash", "login-crash"},
		{"no slash", "main", ""},
		{"empty branch", "", ""},
		{"scope exactly 30 chars", "feat/" + strings.Repeat("a", 30), strings.Repeat("a", 30)},
		{"scope truncated to 30", "feat/" + strings.Repeat("b", 40), strings.Repeat("b", 30)},
		{"hyphens preserved", "feat/user-profile-v2", "user-profile-v2"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := commit.InferScope(tc.branch)
			if got != tc.want {
				t.Errorf("InferScope(%q) = %q, want %q", tc.branch, got, tc.want)
			}
		})
	}
}

// --- BuildBody ---

func TestBuildBody(t *testing.T) {
	files := []changes.File{
		fc('A', "internal/auth/auth.go", 40, 0),
		fc('M', "internal/config/config.go", 3, 1),
		fc('D', "old/file.go", 0, 12),
		{Status: 'R', OldPath: "old_name.go", Path: "new_name.go"},
		{Status: 'A', Path: "logo.png", Binary: true},
	}
	want := []string{
		"- add: internal/auth/auth.go (+40 -0)",
		"- modify: internal/config/config.go (+3 -1)",
		"- remove: old/file.go (+0 -12)",
		"- rename: old_name.go -> new_name.go (+0 -0)",
		"- add: logo.png (binary)",
	}
	got := commit.BuildBody(files)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("BuildBody()\n got: %q\nwant: %q", got, want)
	}
	if got := commit.BuildBody(nil); len(got) != 0 {
		t.Errorf("BuildBody(nil) = %q, want empty", got)
	}
}

// --- inferDescription (via Infer) ---

func TestInfer_description(t *testing.T) {
	cases := []struct {
		name     string
		files    []changes.File
		wantDesc string
	}{
		{"single add", paths('A', "internal/auth/auth.go"), "add auth.go"},
		{"single modify", paths('M', "internal/config/config.go"), "update config.go"},
		{"single delete", paths('D', "internal/old/old.go"), "remove old.go"},
		{"two files", paths('M', "a.go", "b.go"), "update a.go and b.go"},
		{"three files", paths('M', "a.go", "b.go", "c.go"), "update a.go, b.go and c.go"},
		{"many files", paths('M', "a.go", "b.go", "c.go", "d.go", "e.go"), "update a.go, b.go and 3 more files"},
		{"long names fall back to count", paths('M', strings.Repeat("x", 30)+".go", strings.Repeat("y", 30)+".go"), "update 2 files"},
		{"no files", nil, "update files"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := commit.Infer("feat/x", tc.files)
			if msg.Description != tc.wantDesc {
				t.Errorf("Description = %q, want %q", msg.Description, tc.wantDesc)
			}
		})
	}
}

// --- CommitMessage.String ---

func TestCommitMessage_String(t *testing.T) {
	cases := []struct {
		name string
		msg  commit.CommitMessage
		want string
	}{
		{
			name: "with scope",
			msg: commit.CommitMessage{
				Type: "feat", Scope: "user-auth", Description: "update 3 files",
				Body: []string{"- add: internal/auth/auth.go (+4 -0)", "- modify: internal/user/user.go (+1 -1)"},
			},
			want: "feat(user-auth): update 3 files\n\n- add: internal/auth/auth.go (+4 -0)\n- modify: internal/user/user.go (+1 -1)",
		},
		{
			name: "without scope",
			msg: commit.CommitMessage{
				Type: "chore", Scope: "", Description: "update 2 files",
				Body: []string{"add: foo.go", "modify: bar.go"},
			},
			want: "chore: update 2 files\n\nadd: foo.go\nmodify: bar.go",
		},
		{
			name: "no body",
			msg:  commit.CommitMessage{Type: "docs", Scope: "", Description: "update README.md"},
			want: "docs: update README.md",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.msg.String()
			if got != tc.want {
				t.Errorf("String() =\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}

// --- docs-only classification edge cases ---

func TestInferType_docsEdgeCases(t *testing.T) {
	cases := []struct {
		name      string
		branch    string
		porcelain string
		want      string
	}{
		{
			name:      "README.sh is not docs",
			branch:    "feat/docs",
			porcelain: "M  README.sh",
			want:      "feat",
		},
		{
			name:      "CHANGELOG.md is docs",
			branch:    "feat/release",
			porcelain: "M  CHANGELOG.md",
			want:      "docs",
		},
		{
			name:      "mixed doc and code files is not docs-only",
			branch:    "feat/auth",
			porcelain: "M  README.md\nA  internal/auth/auth.go",
			want:      "feat",
		},
		{
			name:      "docs directory counts as doc",
			branch:    "task/docs",
			porcelain: "A  docs/guide.md\nM  docs/reference.md",
			want:      "docs",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := commit.InferType(tc.branch, fromPorcelain(tc.porcelain))
			if got != tc.want {
				t.Errorf("InferType(%q, %q) = %q, want %q", tc.branch, tc.porcelain, got, tc.want)
			}
		})
	}
}

// fromPorcelain converts "XY path" lines into changes.File values.
func fromPorcelain(porcelain string) []changes.File {
	var out []changes.File
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 4 {
			continue
		}
		out = append(out, fc(line[0], strings.TrimSpace(line[3:]), 1, 0))
	}
	return out
}
