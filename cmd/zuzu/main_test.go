package main

import (
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xo/zuzu"
)

// TestMain points the config file of the command at a file that does not
// exist, so that the config of the user does not change the tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "zuzu-config-")
	if err != nil {
		panic(err)
	}
	configPath = func() string { return filepath.Join(dir, "config.yaml") }
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// The sources of the tests, one of each dialect.
const (
	srcMermaid  = "flowchart LR\n  A[Start] --> B[End]\n"
	srcDOT      = "digraph { a -> b -> c }\n"
	srcVegaLite = `{"$schema":"https://vega.github.io/schema/vega-lite/v6.json",` +
		`"data":{"values":[{"a":"A","b":3},{"a":"B","b":5}]},"mark":"bar",` +
		`"encoding":{"x":{"field":"a","type":"nominal"},"y":{"field":"b","type":"quantitative"}}}`
)

// runIO runs the command with args and the standard input in, and returns
// its exit code, its standard output and its standard error.
func runIO(args []string, in string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, strings.NewReader(in), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// write writes a file in dir and returns its path.
func write(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVersion(t *testing.T) {
	t.Parallel()
	if code, out, errs := runIO([]string{"--version"}, ""); code != 0 || out != "zuzu 0.0.0-dev\n" {
		t.Errorf("--version: code %d, %q, %q", code, out, errs)
	}
}

func TestSchemes(t *testing.T) {
	t.Parallel()
	code, out, errs := runIO([]string{"schemes"}, "")
	if code != 0 || !strings.Contains(out, "\ndracula\n") {
		t.Errorf("schemes: code %d, %q, %q", code, out, errs)
	}
}

// TestFormats draws each dialect from the standard input in each format.
func TestFormats(t *testing.T) {
	t.Parallel()
	for _, src := range []string{srcMermaid, srcDOT, srcVegaLite} {
		code, out, errs := runIO(nil, src)
		if code != 0 || !strings.HasPrefix(out, "<svg ") {
			t.Errorf("svg of %.20q: code %d, %.40q, %q", src, code, out, errs)
		}
		code, out, errs = runIO([]string{"-f", "png", "-s", "2"}, src)
		if code != 0 {
			t.Errorf("png of %.20q: code %d, %q", src, code, errs)
		} else if _, err := png.Decode(strings.NewReader(out)); err != nil {
			t.Errorf("png of %.20q: %v", src, err)
		}
		code, out, errs = runIO([]string{"-f", "pdf"}, src)
		if code != 0 || !strings.HasPrefix(out, "%PDF-") {
			t.Errorf("pdf of %.20q: code %d, %.20q, %q", src, code, out, errs)
		}
	}
}

// TestZeroLabel makes sure that --zero-label labels zero on an axis that
// crosses it, and that an axis has no such label without the flag.
func TestZeroLabel(t *testing.T) {
	t.Parallel()
	const src = `{"$schema": "https://vega.github.io/schema/vega-lite/v6.json", "height": 130, "mark": "line",
		"data": {"values": [{"x": 1, "v": -0.55}, {"x": 3, "v": 1.35}]},
		"encoding": {"x": {"field": "x", "type": "ordinal"}, "y": {"field": "v", "type": "quantitative"}}}`
	for _, c := range []struct {
		args []string
		want bool
	}{{nil, false}, {[]string{"--zero-label"}, true}} {
		code, out, errs := runIO(c.args, src)
		if code != 0 || strings.Contains(out, ">0.0<") != c.want {
			t.Errorf("%q: code %d, a label at zero is %v, want %v, %q", c.args, code, !c.want, c.want, errs)
		}
	}
}

// TestOutput makes sure that --output takes the format of its extension,
// and that --format wins over the extension.
func TestOutput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	in := write(t, dir, "flow.mmd", srcMermaid)
	for _, c := range []struct {
		args   []string
		file   string
		prefix string
	}{
		{[]string{"-o", filepath.Join(dir, "a.png"), in}, "a.png", "\x89PNG"},
		{[]string{"-o", filepath.Join(dir, "a.pdf"), in}, "a.pdf", "%PDF-"},
		{[]string{"-o", filepath.Join(dir, "a.svg"), in}, "a.svg", "<svg "},
		{[]string{"-f", "pdf", "-o", filepath.Join(dir, "b.svg"), in}, "b.svg", "%PDF-"},
	} {
		code, out, errs := runIO(c.args, "")
		if code != 0 || out != "" {
			t.Errorf("%v: code %d, %q, %q", c.args, code, out, errs)
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, c.file))
		if err != nil || !strings.HasPrefix(string(data), c.prefix) {
			t.Errorf("%v: %v, %.10q", c.args, err, data)
		}
	}
	if code, out, _ := runIO([]string{"-o", "-", in}, ""); code != 0 || !strings.HasPrefix(out, "<svg ") {
		t.Errorf("-o -: code %d, %.40q", code, out)
	}
}

// TestOutputDir draws several inputs into a folder, one file each, named
// after the input without its extension.
func TestOutputDir(t *testing.T) {
	t.Parallel()
	dir, out := t.TempDir(), t.TempDir()
	files := []string{
		write(t, dir, "flow.mmd", srcMermaid),
		write(t, dir, "graph.gv", srcDOT),
		write(t, dir, "sales.vl.json", srcVegaLite),
	}
	code, stdout, errs := runIO(append([]string{"--output-dir", out, "-f", "png"}, files...), "")
	if code != 0 || stdout != "" {
		t.Fatalf("code %d, %q, %q", code, stdout, errs)
	}
	for _, name := range []string{"flow.png", "graph.png", "sales.png"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Error(err)
		}
	}
}

// TestAnInputFails makes sure that an input that fails does not stop the
// others, and that the command then exits with 1.
func TestAnInputFails(t *testing.T) {
	t.Parallel()
	dir, out := t.TempDir(), t.TempDir()
	bad := write(t, dir, "bad.mmd", "flowchart LR\n  A[[[ --> \n")
	good := write(t, dir, "good.mmd", srcMermaid)
	code, _, errs := runIO([]string{"--output-dir", out, bad, good}, "")
	if code != 1 || !strings.Contains(errs, "Error: "+bad+": ") {
		t.Errorf("code %d, %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(out, "good.svg")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(out, "bad.svg")); err == nil {
		t.Error("the input that failed wrote an output")
	}
}

// TestErrors runs the command lines that are errors, and checks that each
// writes its error and draws nothing.
func TestErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	in := write(t, dir, "flow.mmd", srcMermaid)
	other := write(t, dir, "other.mmd", srcMermaid)
	same := filepath.Join(t.TempDir(), "flow.mmd")
	if err := os.WriteFile(same, []byte(srcMermaid), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{in, other}, "several inputs need --output-dir"},
		{[]string{"-o", "x.svg", "--output-dir", dir, in}, "not both"},
		{[]string{"--output-dir", dir, "-"}, "has no name"},
		{[]string{"-o", "x.svg", "-", "-"}, "several inputs need --output-dir"},
		{[]string{"--output-dir", filepath.Join(dir, "none"), in}, "reading the output folder"},
		{[]string{"--output-dir", dir, in, same}, "both write"},
		{[]string{"-o", filepath.Join(dir, "x.txt"), in}, `the extension ".txt"`},
		{[]string{"-f", "bmp", in}, "invalid value"},
		{[]string{"--scheme", "nosuch", in}, `the scheme "nosuch" does not exist`},
		{[]string{"-b", "nosuch", in}, `the background "nosuch"`},
		{[]string{"--tz", "Nowhere/Nothing", in}, "reading the time zone"},
		{[]string{"-w", "-5", in}, "cannot be negative"},
		{[]string{"--fonts", dir, "--system-fonts", in}, "not both"},
		{[]string{filepath.Join(dir, "none.mmd")}, "reading the input"},
	} {
		code, out, errs := runIO(c.args, srcMermaid)
		if code != 1 || out != "" || !strings.Contains(errs, c.want) {
			t.Errorf("%v: code %d, %.40q, %q, want %q", c.args, code, out, errs, c.want)
		}
	}
}

func TestBaseName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"a/sales.vl.json":  "sales",
		"a/sales.VG.JSON":  "sales",
		"flow.mmd":         "flow",
		"graph.gv":         "graph",
		"spec.json":        "spec",
		"noext":            "noext",
		".vl.json":         ".vl",
		"x.vegalite.json":  "x",
		"dir.d/flow.chart": "flow",
	} {
		if got := baseName(in); got != want {
			t.Errorf("baseName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFileDialect(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		flag, file string
		want       zuzu.Dialect
	}{
		{dialectAuto, "a.vl.json", zuzu.VegaLite},
		{dialectAuto, "a.vg.json", zuzu.Vega},
		{dialectAuto, "a.MMD", zuzu.Mermaid},
		{dialectAuto, "a.dot", zuzu.DOT},
		{dialectAuto, "a.json", 0},
		{dialectAuto, "-", 0},
		{dialectDOT, "a.mmd", zuzu.DOT},
		{dialectVega, "-", zuzu.Vega},
	} {
		o := options{dialect: c.flag}
		if got := o.fileDialect(c.file); got != c.want {
			t.Errorf("fileDialect(%q) with %s = %d, want %d", c.file, c.flag, got, c.want)
		}
	}
}

// TestLoader makes sure that a spec loads a file of the folder of the
// input, and an http url only with --allow-http.
func TestLoader(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("a,b\nA,3\nB,5\n"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	write(t, dir, "data.csv", "a,b\nA,3\nB,5\n")
	spec := func(url string) string {
		return `{"$schema":"https://vega.github.io/schema/vega-lite/v6.json","data":{"url":"` + url + `"},` +
			`"mark":"bar","encoding":{"x":{"field":"a","type":"nominal"},"y":{"field":"b","type":"quantitative"}}}`
	}
	local := write(t, dir, "local.vl.json", spec("data.csv"))
	if code, out, errs := runIO([]string{"-q", local}, ""); code != 0 || !strings.Contains(out, "<path") {
		t.Errorf("a local file: code %d, %q", code, errs)
	}
	remote := write(t, dir, "remote.vl.json", spec(srv.URL+"/data.csv"))
	if _, _, errs := runIO([]string{remote}, ""); !strings.Contains(errs, "needs --allow-http") {
		t.Errorf("an http url without --allow-http: %q", errs)
	}
	if code, _, errs := runIO([]string{"--allow-http", remote}, ""); code != 0 || strings.Contains(errs, "allow-http") {
		t.Errorf("an http url with --allow-http: code %d, %q", code, errs)
	}
}

// TestConfig makes sure that config.yaml gives the defaults of the flags,
// and that the command line wins over it. It is not parallel, because it
// changes configPath.
func TestConfig(t *testing.T) { //nolint:paralleltest // it changes configPath
	path := write(t, t.TempDir(), "config.yaml", "format: png\nmode: dark\n")
	old := configPath
	configPath = func() string { return path }
	defer func() { configPath = old }()
	if code, out, errs := runIO(nil, srcDOT); code != 0 || !strings.HasPrefix(out, "\x89PNG") {
		t.Errorf("config: code %d, %.10q, %q", code, out, errs)
	}
	if code, out, errs := runIO([]string{"-f", "svg"}, srcDOT); code != 0 || !strings.HasPrefix(out, "<svg ") {
		t.Errorf("the command line over the config: code %d, %.10q, %q", code, out, errs)
	}
	if got := configIn(t.TempDir()); filepath.Base(got) != "config.yaml" {
		t.Errorf("configIn of an empty folder = %q", got)
	}
	ymlDir := t.TempDir()
	write(t, ymlDir, "config.yml", "")
	if got := configIn(ymlDir); filepath.Base(got) != "config.yml" {
		t.Errorf("configIn with config.yml = %q", got)
	}
}

// TestWriteFileLeavesNoPart makes sure that an output that cannot be
// written leaves no file behind.
func TestWriteFileLeavesNoPart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := writeFile(filepath.Join(dir, "none", "x.svg"), []byte("x")); err == nil {
		t.Error("writing into a folder that does not exist did not fail")
	}
	path := filepath.Join(dir, "x.svg")
	if err := writeFile(path, []byte("data")); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("the folder holds %d files, want 1: %v", len(entries), err)
	}
}
