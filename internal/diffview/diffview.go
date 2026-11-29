// Package diffview renders the working tree changes (staged, unstaged and
// untracked) as a readable summary followed by the full colored patch.
package diffview

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"

	"github.com/chrisatdev/gf/internal/changes"
	"github.com/chrisatdev/gf/internal/gitexec"
)

// emptyTree is git's well-known empty tree object, used as base before the
// first commit exists.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// injectable dependencies — override in tests.
var (
	gitOutput = gitexec.Output
	gitPatch  = rawGit
	readFile  = os.ReadFile
	isTTY     = stdoutIsTTY
	runPager  = pageOutput
)

// Options configures the diff view.
type Options struct {
	Paths []string // restrict to these paths; empty means the whole repo
}

// Execute prints the summary and patch of all uncommitted changes. When stdout
// is a terminal the output is colored and shown through git's pager.
func Execute(opts Options) error {
	color := isTTY()
	out, err := Render(opts, color)
	if err != nil {
		return err
	}
	if out == "" {
		fmt.Println("No changes.")
		return nil
	}
	if color {
		return runPager(out)
	}
	_, err = io.WriteString(os.Stdout, out)
	return err
}

// Render builds the full diff view text.
func Render(opts Options, color bool) (string, error) {
	base := "HEAD"
	if _, err := gitOutput("rev-parse", "--verify", "-q", "HEAD"); err != nil {
		base = emptyTree
	}

	diffArgs := append([]string{base, "--"}, opts.Paths...)
	files, err := changes.Collect(gitOutput, diffArgs...)
	if err != nil {
		return "", fmt.Errorf("gf diff: %w", err)
	}

	untracked, err := untrackedFiles(opts.Paths)
	if err != nil {
		return "", fmt.Errorf("gf diff: %w", err)
	}
	files = append(files, untracked...)
	if len(files) == 0 {
		return "", nil
	}

	var sb strings.Builder
	writeSummary(&sb, files, color)

	colorFlag := "--color=never"
	if color {
		colorFlag = "--color=always"
	}
	patch, err := gitPatch(append([]string{"diff", colorFlag, "-M"}, diffArgs...)...)
	if err != nil {
		return "", fmt.Errorf("gf diff: %w", err)
	}
	if patch != "" {
		sb.WriteString("\n")
		sb.WriteString(patch)
	}
	for _, f := range untracked {
		p, err := gitPatch("diff", colorFlag, "--no-index", "--", "/dev/null", f.Path)
		if err != nil {
			return "", fmt.Errorf("gf diff: %w", err)
		}
		sb.WriteString("\n")
		sb.WriteString(p)
	}
	return sb.String(), nil
}

// untrackedFiles lists untracked (non-ignored) files with their line counts.
func untrackedFiles(paths []string) ([]changes.File, error) {
	out, err := gitOutput(append([]string{"ls-files", "--others", "--exclude-standard", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	var files []changes.File
	for _, p := range strings.Split(out, "\n") {
		if p == "" {
			continue
		}
		f := changes.File{Status: '?', Path: p}
		if data, err := readFile(p); err == nil {
			if bytes.IndexByte(data, 0) >= 0 {
				f.Binary = true
			} else {
				f.Added = countLines(data)
			}
		}
		files = append(files, f)
	}
	return files, nil
}

func countLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	n := bytes.Count(data, []byte("\n"))
	if data[len(data)-1] != '\n' {
		n++
	}
	return n
}

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiGreen  = "\x1b[32m"
	ansiRed    = "\x1b[31m"
	ansiYellow = "\x1b[33m"
	ansiCyan   = "\x1b[36m"
)

var statusNames = map[byte]string{
	'A': "added",
	'M': "modified",
	'D': "deleted",
	'R': "renamed",
	'C': "copied",
	'T': "type changed",
	'?': "untracked",
}

// writeSummary prints a header with totals and one aligned row per file:
//
//	3 files changed, +52 -3
//
//	  modified   internal/push/push.go   +10  -2
//	  renamed    old.go -> new.go         +1  -1
func writeSummary(w io.Writer, files []changes.File, color bool) {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return code + s + ansiReset
	}

	added, deleted := changes.Totals(files)
	noun := "files"
	if len(files) == 1 {
		noun = "file"
	}
	fmt.Fprintf(w, "%s, %s %s\n\n",
		paint(ansiBold, fmt.Sprintf("%d %s changed", len(files), noun)),
		paint(ansiGreen, fmt.Sprintf("+%d", added)),
		paint(ansiRed, fmt.Sprintf("-%d", deleted)))

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, f := range files {
		name, ok := statusNames[f.Status]
		if !ok {
			name = string(f.Status)
		}
		path := f.Path
		if f.OldPath != "" {
			path = f.OldPath + " -> " + f.Path
		}
		stat := paint(ansiGreen, fmt.Sprintf("+%d", f.Added)) + "\t" + paint(ansiRed, fmt.Sprintf("-%d", f.Deleted))
		if f.Binary {
			stat = "binary\t"
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", paint(statusColor(f.Status), name), path, stat)
	}
	tw.Flush()
}

func statusColor(s byte) string {
	switch s {
	case 'A', '?':
		return ansiGreen
	case 'D':
		return ansiRed
	case 'R', 'C':
		return ansiCyan
	default:
		return ansiYellow
	}
}

// rawGit runs git and returns stdout untrimmed. `git diff --no-index` exits 1
// when files differ, which is not an error here.
func rawGit(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 && stderr.Len() == 0 {
			return stdout.String(), nil
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func stdoutIsTTY() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// pageOutput shows text through git's configured pager (core.pager, $GIT_PAGER,
// $PAGER, or less), falling back to stdout.
func pageOutput(text string) error {
	pager, err := gitOutput("var", "GIT_PAGER")
	if err != nil || pager == "" || pager == "cat" {
		_, err := io.WriteString(os.Stdout, text)
		return err
	}
	cmd := exec.Command("sh", "-c", pager)
	cmd.Stdin = strings.NewReader(text)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if os.Getenv("LESS") == "" {
		cmd.Env = append(cmd.Env, "LESS=FRX")
	}
	return cmd.Run()
}
