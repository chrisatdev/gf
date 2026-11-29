package diffview

import (
	"errors"
	"strings"
	"testing"
)

func fakeGit(t *testing.T, hasHead bool, untracked string) *[][]string {
	t.Helper()
	var patchCalls [][]string
	origOut, origPatch, origRead := gitOutput, gitPatch, readFile
	gitOutput = func(args ...string) (string, error) {
		switch args[0] {
		case "rev-parse":
			if !hasHead {
				return "", errors.New("no HEAD")
			}
			return "abc", nil
		case "ls-files":
			return untracked, nil
		case "diff":
			if args[3] == "--name-status" {
				return "M\x00a.go\x00R100\x00old.go\x00new.go\x00", nil
			}
			return "10\t2\ta.go\x000\t0\t\x00old.go\x00new.go\x00", nil
		}
		return "", nil
	}
	gitPatch = func(args ...string) (string, error) {
		patchCalls = append(patchCalls, args)
		return "PATCH " + strings.Join(args, " ") + "\n", nil
	}
	readFile = func(string) ([]byte, error) { return []byte("one\ntwo\nthree"), nil }
	t.Cleanup(func() { gitOutput, gitPatch, readFile = origOut, origPatch, origRead })
	return &patchCalls
}

func TestRender_SummaryAndPatch(t *testing.T) {
	calls := fakeGit(t, true, "notes.txt")

	got, err := Render(Options{}, false)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"3 files changed, +13 -2\n",
		"modified",
		"a.go",
		"+10",
		"-2",
		"old.go -> new.go",
		"untracked",
		"notes.txt",
		"+3",
		"PATCH diff --color=never -M HEAD --\n",
		"PATCH diff --color=never --no-index -- /dev/null notes.txt\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b[") {
		t.Errorf("uncolored output contains ANSI codes:\n%q", got)
	}
	if len(*calls) != 2 {
		t.Errorf("patch calls = %q", *calls)
	}
}

func TestRender_PathsAndNoHead(t *testing.T) {
	calls := fakeGit(t, false, "")

	if _, err := Render(Options{Paths: []string{"a.go"}}, true); err != nil {
		t.Fatal(err)
	}
	want := "diff --color=always -M " + emptyTree + " -- a.go"
	if got := strings.Join((*calls)[0], " "); got != want {
		t.Errorf("patch call = %q, want %q", got, want)
	}
}

func TestRender_NoChanges(t *testing.T) {
	orig := gitOutput
	gitOutput = func(args ...string) (string, error) { return "", nil }
	t.Cleanup(func() { gitOutput = orig })

	got, err := Render(Options{}, false)
	if err != nil || got != "" {
		t.Errorf("Render() = %q, %v; want empty", got, err)
	}
}
