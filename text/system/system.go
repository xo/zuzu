// Package system returns the font folders of the platform as one file
// system, which a caller gives to zuzu.WithFonts (D62):
//
//	fonts := zuzu.WithFonts(system.Fonts())
//	c, report, err := zuzu.Parse(src, fonts)
//	img, report, err := c.Image(ctx, fonts)
//
// zuzu reads no file of its own (hard rule 7). Only a program that calls
// Fonts reads the fonts of the system, and its output then depends on the
// fonts of the machine. A test that must give the same bytes on every
// machine gives zuzu fonts that the test brings (hard rule 6, D16).
package system

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Fonts returns the font folders of the platform that exist, as one file
// system. Each folder is a folder of the root of the file system, with a
// fixed name:
//
//   - On Linux and the other systems of Unix: usr-share-fonts for
//     /usr/share/fonts, usr-local-share-fonts for /usr/local/share/fonts,
//     data-home-fonts for $XDG_DATA_HOME/fonts, or ~/.local/share/fonts
//     when XDG_DATA_HOME is not set, and home-fonts for ~/.fonts.
//   - On macOS: system-library-fonts for /System/Library/Fonts,
//     library-fonts for /Library/Fonts and home-library-fonts for
//     ~/Library/Fonts.
//   - On Windows: windows-fonts for %WINDIR%\Fonts and local-app-data-fonts
//     for %LOCALAPPDATA%\Microsoft\Windows\Fonts.
//
// The root lists the folders in the order of their names, and text.Set
// visits them in that order. So a font of the home folder comes before a
// font of /usr/local or of the system with the same family and face, and
// wins. Fonts skips a folder that does not exist when it is called. On a
// platform with no font folders, such as WebAssembly, it returns an empty
// file system.
//
// Fonts reads no font. zuzu.WithFonts reads the names of the faces once
// for each call of WithFonts, so a caller makes the option once and gives
// it to Parse and to each render.
func Fonts() fs.FS {
	home, _ := os.UserHomeDir()
	var out folders
	for _, f := range folderList(runtime.GOOS, os.Getenv, home) {
		if st, err := os.Stat(f.path); err == nil && st.IsDir() {
			out = append(out, mount{name: f.name, fsys: os.DirFS(f.path)})
		}
	}
	return out
}

// folder is a font folder of a platform, with its name in the file system
// of Fonts.
type folder struct {
	name string
	path string
}

// folderList returns the font folders of a platform, sorted by their
// names. getenv reads a variable of the environment, and home is the home
// folder. A folder of the home folder, or of a variable that is not set or
// is not an absolute path, is left out.
func folderList(goos string, getenv func(string) string, home string) []folder {
	var out []folder
	// add adds a folder under a base folder, unless the base is not an
	// absolute path.
	add := func(name, base string, elem ...string) {
		if base == "" || !isAbs(goos, base) {
			return
		}
		out = append(out, folder{name: name, path: joinPath(goos, base, elem...)})
	}
	switch goos {
	case "windows":
		add("windows-fonts", getenv("WINDIR"), "Fonts")
		add("local-app-data-fonts", getenv("LOCALAPPDATA"), "Microsoft", "Windows", "Fonts")
	case "darwin", "ios":
		add("system-library-fonts", "/System/Library/Fonts")
		add("library-fonts", "/Library/Fonts")
		add("home-library-fonts", home, "Library", "Fonts")
	case "linux", "android", "freebsd", "openbsd", "netbsd", "dragonfly", "solaris", "illumos", "aix":
		add("usr-share-fonts", "/usr/share/fonts")
		add("usr-local-share-fonts", "/usr/local/share/fonts")
		if data := getenv("XDG_DATA_HOME"); data != "" && isAbs(goos, data) {
			add("data-home-fonts", data, "fonts")
		} else {
			add("data-home-fonts", home, ".local", "share", "fonts")
		}
		add("home-fonts", home, ".fonts")
	}
	slices.SortFunc(out, func(a, b folder) int { return strings.Compare(a.name, b.name) })
	return out
}

// isAbs reports whether a path is absolute on a platform. A path of
// Windows starts with a drive, such as C:\, or with two separators.
func isAbs(goos, p string) bool {
	if goos != "windows" {
		return strings.HasPrefix(p, "/")
	}
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") {
		return true
	}
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// joinPath joins the elements of a path with the separator of a platform.
func joinPath(goos, base string, elem ...string) string {
	if goos == runtime.GOOS {
		return filepath.Join(append([]string{base}, elem...)...)
	}
	sep := "/"
	if goos == "windows" {
		sep = `\`
	}
	return strings.Join(append([]string{strings.TrimRight(base, `/\`)}, elem...), sep)
}

// mount is a folder of the file system of Fonts, under its name.
type mount struct {
	name string
	fsys fs.FS
}

// folders is the file system of Fonts: a root that holds each folder under
// its name, sorted by the names.
type folders []mount

// Open satisfies fs.FS.
func (f folders) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return &rootDir{f: f}, nil
	}
	m, rest, ok := f.find(name)
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	file, err := m.fsys.Open(rest)
	if err != nil {
		return nil, rename(err, name)
	}
	if rest == "." {
		return mountDir{File: file, name: m.name}, nil
	}
	return file, nil
}

// ReadDir satisfies fs.ReadDirFS.
func (f folders) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return f.entries(), nil
	}
	m, rest, ok := f.find(name)
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	out, err := fs.ReadDir(m.fsys, rest)
	if err != nil {
		return out, rename(err, name)
	}
	return out, nil
}

// find returns the folder of a name that is not the root, and the name in
// that folder.
func (f folders) find(name string) (mount, string, bool) {
	first, rest, _ := strings.Cut(name, "/")
	if rest == "" {
		rest = "."
	}
	for _, m := range f {
		if m.name == first {
			return m, rest, true
		}
	}
	return mount{}, "", false
}

// entries returns an entry for each folder of the root.
func (f folders) entries() []fs.DirEntry {
	out := make([]fs.DirEntry, 0, len(f))
	for _, m := range f {
		out = append(out, mountEntry{m})
	}
	return out
}

// rename returns an error of a path with the name of the path in the file
// system of Fonts.
func rename(err error, name string) error {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return &fs.PathError{Op: pe.Op, Path: name, Err: pe.Err}
	}
	return err
}

// rootDir is the root of the file system of Fonts, opened.
type rootDir struct {
	f      folders
	offset int
}

// Stat satisfies fs.File.
func (d *rootDir) Stat() (fs.FileInfo, error) {
	return dirInfo{name: "."}, nil
}

// Read satisfies fs.File. The root is a folder, which has no bytes.
func (d *rootDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: ".", Err: fs.ErrInvalid}
}

// Close satisfies fs.File.
func (d *rootDir) Close() error {
	return nil
}

// ReadDir satisfies fs.ReadDirFile.
func (d *rootDir) ReadDir(n int) ([]fs.DirEntry, error) {
	all := d.f.entries()
	rest := all[min(d.offset, len(all)):]
	if n <= 0 {
		d.offset = len(all)
		return rest, nil
	}
	if len(rest) == 0 {
		return nil, io.EOF
	}
	rest = rest[:min(n, len(rest))]
	d.offset += len(rest)
	return rest, nil
}

// mountDir is the opened folder of a mount, which takes the name of the
// mount.
type mountDir struct {
	fs.File

	name string
}

// Stat satisfies fs.File.
func (d mountDir) Stat() (fs.FileInfo, error) {
	st, err := d.File.Stat()
	if err != nil {
		return nil, err
	}
	return dirInfo{name: d.name, mode: st.Mode(), mod: st.ModTime()}, nil
}

// ReadDir satisfies fs.ReadDirFile.
func (d mountDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if rd, ok := d.File.(fs.ReadDirFile); ok {
		return rd.ReadDir(n)
	}
	return nil, &fs.PathError{Op: "readdir", Path: d.name, Err: fs.ErrInvalid}
}

// mountEntry is the entry of a mount in the root.
type mountEntry struct {
	m mount
}

// Name satisfies fs.DirEntry.
func (e mountEntry) Name() string { return e.m.name }

// IsDir satisfies fs.DirEntry.
func (e mountEntry) IsDir() bool { return true }

// Type satisfies fs.DirEntry.
func (e mountEntry) Type() fs.FileMode { return fs.ModeDir }

// Info satisfies fs.DirEntry.
func (e mountEntry) Info() (fs.FileInfo, error) {
	st, err := fs.Stat(e.m.fsys, ".")
	if err != nil {
		return nil, err
	}
	return dirInfo{name: e.m.name, mode: st.Mode(), mod: st.ModTime()}, nil
}

// dirInfo is the information of a folder of the root.
type dirInfo struct {
	name string
	mode fs.FileMode
	mod  time.Time
}

// Name satisfies fs.FileInfo.
func (i dirInfo) Name() string { return i.name }

// Size satisfies fs.FileInfo.
func (i dirInfo) Size() int64 { return 0 }

// Mode satisfies fs.FileInfo.
func (i dirInfo) Mode() fs.FileMode {
	if i.mode == 0 {
		return fs.ModeDir | 0o555
	}
	return i.mode
}

// ModTime satisfies fs.FileInfo.
func (i dirInfo) ModTime() time.Time { return i.mod }

// IsDir satisfies fs.FileInfo.
func (i dirInfo) IsDir() bool { return true }

// Sys satisfies fs.FileInfo.
func (i dirInfo) Sys() any { return nil }
