package changes

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	ns := "M\x00internal/push/push.go\x00A\x00new file.go\x00R087\x00old.go\x00renamed.go\x00D\x00gone.txt\x00A\x00logo.png\x00"
	num := "10\t2\tinternal/push/push.go\x005\t0\tnew file.go\x001\t1\t\x00old.go\x00renamed.go\x000\t3\tgone.txt\x00-\t-\tlogo.png\x00"

	got := Parse(ns, num)
	want := []File{
		{Status: 'M', Path: "internal/push/push.go", Added: 10, Deleted: 2},
		{Status: 'A', Path: "new file.go", Added: 5},
		{Status: 'R', Path: "renamed.go", OldPath: "old.go", Added: 1, Deleted: 1},
		{Status: 'D', Path: "gone.txt", Deleted: 3},
		{Status: 'A', Path: "logo.png", Binary: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse()\n got: %+v\nwant: %+v", got, want)
	}

	wantLabels := []string{
		"modify: internal/push/push.go (+10 -2)",
		"add: new file.go (+5 -0)",
		"rename: old.go -> renamed.go (+1 -1)",
		"remove: gone.txt (+0 -3)",
		"add: logo.png (binary)",
	}
	if l := Labels(got); !reflect.DeepEqual(l, wantLabels) {
		t.Errorf("Labels()\n got: %q\nwant: %q", l, wantLabels)
	}

	if a, d := Totals(got); a != 16 || d != 6 {
		t.Errorf("Totals() = %d,%d want 16,6", a, d)
	}
}

func TestParse_Empty(t *testing.T) {
	if got := Parse("", ""); len(got) != 0 {
		t.Errorf("Parse(empty) = %v, want none", got)
	}
}

func TestCollect_RunsNameStatusAndNumstat(t *testing.T) {
	var calls [][]string
	git := func(args ...string) (string, error) {
		calls = append(calls, args)
		if args[3] == "--name-status" {
			return "M\x00a.go\x00", nil
		}
		return "3\t1\ta.go\x00", nil
	}
	files, err := Staged(git)
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := [][]string{
		{"diff", "-z", "-M", "--name-status", "--cached"},
		{"diff", "-z", "-M", "--numstat", "--cached"},
	}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Errorf("calls = %q, want %q", calls, wantCalls)
	}
	if len(files) != 1 || files[0].Added != 3 || files[0].Deleted != 1 {
		t.Errorf("files = %+v", files)
	}
}
