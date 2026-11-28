package system

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

// TestTheFoldersOfEachPlatform checks the font folders that each platform
// gives, from an environment and a home folder that the test makes up, so
// that no test reads the fonts of the machine (hard rule 6).
func TestTheFoldersOfEachPlatform(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	for _, tt := range []struct {
		goos string
		vars map[string]string
		home string
		want []folder
	}{{
		goos: "linux", home: "/home/a",
		want: []folder{
			{"data-home-fonts", "/home/a/.local/share/fonts"}, {"home-fonts", "/home/a/.fonts"},
			{"usr-local-share-fonts", "/usr/local/share/fonts"}, {"usr-share-fonts", "/usr/share/fonts"},
		},
	}, {
		goos: "linux", home: "/home/a", vars: map[string]string{"XDG_DATA_HOME": "/data"},
		want: []folder{
			{"data-home-fonts", "/data/fonts"}, {"home-fonts", "/home/a/.fonts"},
			{"usr-local-share-fonts", "/usr/local/share/fonts"}, {"usr-share-fonts", "/usr/share/fonts"},
		},
	}, {
		// A relative XDG_DATA_HOME does not count, and no home leaves out
		// the folders of the home.
		goos: "freebsd", vars: map[string]string{"XDG_DATA_HOME": "data"},
		want: []folder{{"usr-local-share-fonts", "/usr/local/share/fonts"}, {"usr-share-fonts", "/usr/share/fonts"}},
	}, {
		goos: "darwin", home: "/Users/a",
		want: []folder{
			{"home-library-fonts", "/Users/a/Library/Fonts"}, {"library-fonts", "/Library/Fonts"},
			{"system-library-fonts", "/System/Library/Fonts"},
		},
	}, {
		goos: "windows", home: `C:\Users\a`, vars: map[string]string{"WINDIR": `C:\Windows`, "LOCALAPPDATA": `C:\Users\a\AppData\Local`},
		want: []folder{
			{"local-app-data-fonts", `C:\Users\a\AppData\Local\Microsoft\Windows\Fonts`}, {"windows-fonts", `C:\Windows\Fonts`},
		},
	}, {
		goos: "windows",
	}, {
		goos: "wasip1", home: "/home/a",
	}, {
		goos: "js", home: "/home/a",
	}} {
		got := folderList(tt.goos, env(tt.vars), tt.home)
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s %v %q: got %v, want %v", tt.goos, tt.vars, tt.home, got, tt.want)
		}
	}
}

// TestTheFoldersAreOneFileSystem checks the file system of two folders that
// the test makes, with fstest.TestFS.
func TestTheFoldersAreOneFileSystem(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, p := range []string{"a/x.ttf", "a/sub/y.otf", "b/z.woff2"} {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(p), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fsys := folders{
		{name: "one", fsys: os.DirFS(filepath.Join(dir, "a"))},
		{name: "two", fsys: os.DirFS(filepath.Join(dir, "b"))},
	}
	if err := fstest.TestFS(fsys, "one/x.ttf", "one/sub/y.otf", "two/z.woff2"); err != nil {
		t.Fatal(err)
	}
	if b, err := fs.ReadFile(fsys, "one/sub/y.otf"); err != nil || string(b) != "a/sub/y.otf" {
		t.Errorf("reading one/sub/y.otf: %q, %v", b, err)
	}
	if _, err := fsys.Open("three/x.ttf"); !os.IsNotExist(err) {
		t.Errorf("opening a folder that does not exist: %v", err)
	}
	if err := fstest.TestFS(folders(nil)); err != nil {
		t.Errorf("an empty file system: %v", err)
	}
}

// TestFontsReadsOnlyFoldersThatExist checks that Fonts gives a folder of
// each name at most once and that each one opens, without reading a font
// of the machine.
func TestFontsReadsOnlyFoldersThatExist(t *testing.T) {
	t.Parallel()
	entries, err := fs.ReadDir(Fonts(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
		if !e.IsDir() {
			t.Errorf("%s is not a folder", e.Name())
		}
	}
	if !slices.IsSorted(names) || len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("the folders are not sorted once each: %v", names)
	}
}
