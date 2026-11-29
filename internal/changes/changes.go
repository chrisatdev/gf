// Package changes parses git diff output into per-file change records with
// status and line statistics. It is shared by commit generation, the
// changelog, and the diff viewer.
package changes

import (
	"fmt"
	"strconv"
	"strings"
)

// File describes a single changed file.
type File struct {
	Status  byte   // 'A' added, 'M' modified, 'D' deleted, 'R' renamed, 'C' copied, 'T' type change, '?' untracked
	Path    string // current path (destination path for renames/copies)
	OldPath string // source path for renames/copies
	Added   int    // lines added
	Deleted int    // lines deleted
	Binary  bool   // true when git reports no line statistics
}

// Verb returns the short action word used in commit bodies and changelogs.
func (f File) Verb() string {
	switch f.Status {
	case 'A':
		return "add"
	case 'D':
		return "remove"
	case 'R':
		return "rename"
	case 'C':
		return "copy"
	case '?':
		return "untracked"
	default:
		return "modify"
	}
}

// Label is the one-line human description of the change, e.g.
//
//	modify: internal/push/push.go (+10 -2)
//	rename: old.go -> new.go (+0 -0)
//	add: logo.png (binary)
func (f File) Label() string {
	path := f.Path
	if f.OldPath != "" {
		path = f.OldPath + " -> " + f.Path
	}
	return fmt.Sprintf("%s: %s %s", f.Verb(), path, f.Stat())
}

// Stat renders the line statistics: "(+A -D)" or "(binary)".
func (f File) Stat() string {
	if f.Binary {
		return "(binary)"
	}
	return fmt.Sprintf("(+%d -%d)", f.Added, f.Deleted)
}

// Labels returns Label() for every file, in order.
func Labels(files []File) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Label())
	}
	return out
}

// Totals sums added and deleted lines across files.
func Totals(files []File) (added, deleted int) {
	for _, f := range files {
		added += f.Added
		deleted += f.Deleted
	}
	return added, deleted
}

// Parse combines the NUL-separated outputs of
// `git diff -z -M --name-status` and `git diff -z -M --numstat`
// (same revision arguments) into a list of files, ordered as in name-status.
func Parse(nameStatusZ, numstatZ string) []File {
	stats := parseNumstat(numstatZ)

	var files []File
	toks := splitZ(nameStatusZ)
	for i := 0; i < len(toks); {
		st := strings.TrimSpace(toks[i])
		if st == "" {
			i++
			continue
		}
		f := File{Status: st[0]}
		if (f.Status == 'R' || f.Status == 'C') && i+2 < len(toks) {
			f.OldPath, f.Path = toks[i+1], toks[i+2]
			i += 3
		} else if i+1 < len(toks) {
			f.Path = toks[i+1]
			i += 2
		} else {
			break
		}
		if s, ok := stats[f.Path]; ok {
			f.Added, f.Deleted, f.Binary = s.added, s.deleted, s.binary
		}
		files = append(files, f)
	}
	return files
}

type lineStat struct {
	added, deleted int
	binary         bool
}

// parseNumstat parses `git diff -z --numstat` output keyed by destination path.
// Records are "A\tD\tpath\0", or "A\tD\t\0old\0new\0" for renames/copies.
func parseNumstat(z string) map[string]lineStat {
	out := make(map[string]lineStat)
	toks := splitZ(z)
	for i := 0; i < len(toks); {
		fields := strings.SplitN(toks[i], "\t", 3)
		if len(fields) != 3 {
			i++
			continue
		}
		path := fields[2]
		i++
		if path == "" && i+1 < len(toks) {
			path = toks[i+1] // destination of rename/copy
			i += 2
		}
		var s lineStat
		if fields[0] == "-" || fields[1] == "-" {
			s.binary = true
		} else {
			s.added, _ = strconv.Atoi(strings.TrimSpace(fields[0]))
			s.deleted, _ = strconv.Atoi(strings.TrimSpace(fields[1]))
		}
		out[path] = s
	}
	return out
}

func splitZ(z string) []string {
	z = strings.TrimRight(z, "\x00\n")
	if z == "" {
		return nil
	}
	return strings.Split(z, "\x00")
}

// GitRunner returns the stdout of a git command.
type GitRunner func(args ...string) (string, error)

// Staged returns the changes currently in the index relative to HEAD.
func Staged(git GitRunner) ([]File, error) {
	return Collect(git, "--cached")
}

// Collect runs `git diff -z -M` with the given revision/path arguments for both
// name-status and numstat and returns the parsed files.
func Collect(git GitRunner, diffArgs ...string) ([]File, error) {
	ns, err := git(diffCmd("--name-status", diffArgs)...)
	if err != nil {
		return nil, err
	}
	num, err := git(diffCmd("--numstat", diffArgs)...)
	if err != nil {
		return nil, err
	}
	return Parse(ns, num), nil
}

func diffCmd(mode string, diffArgs []string) []string {
	args := []string{"diff", "-z", "-M", mode}
	return append(args, diffArgs...)
}
