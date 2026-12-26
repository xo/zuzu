package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xo/zuzu"
	"github.com/xo/zuzu/elk"
	"github.com/xo/zuzu/icons/carbon"
	"github.com/xo/zuzu/icons/fa"
	"github.com/xo/zuzu/icons/k8s"
	"github.com/xo/zuzu/icons/mdi"
	zcolor "github.com/xo/zuzu/internal/color"
	"github.com/xo/zuzu/text"
	"github.com/xo/zuzu/text/emoji"
	"github.com/xo/zuzu/text/excalifont"
	"github.com/xo/zuzu/text/humanist"
	"github.com/xo/zuzu/text/math"
	"github.com/xo/zuzu/text/mono"
	"github.com/xo/zuzu/text/rounded"
	"github.com/xo/zuzu/text/serif"
	"github.com/xo/zuzu/text/system"
	"github.com/xo/zuzu/theme"
)

// errFailed is the error of renderFiles when an input fails. The command
// already wrote the error of each input, so run writes nothing more.
var errFailed = errors.New("an input failed")

// maxInputSize is the size of the largest input that the command reads.
const maxInputSize = 64 << 20

// maxHTTPSize is the size of the largest file that a spec loads from an
// http url, and httpTimeout is the time that the load can take.
const (
	maxHTTPSize = 64 << 20
	httpTimeout = 30 * time.Second
)

// job is one input and where its output goes.
type job struct {
	// in is the path of the input, or "-" for the standard input.
	in string
	// out is the path of the output, or "" for the standard output.
	out string
}

// renderFiles draws each file, or the standard input when there is no
// file. It checks the command line and every output path before it draws
// anything. It writes the error of each input that fails, goes on with the
// next input, and returns errFailed at the end when one failed.
func (o *options) renderFiles(ctx context.Context, files []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(files) == 0 {
		if isTerminal(stdin) {
			return errors.New("no input: give a file, or the source on the standard input. Try zuzu --help")
		}
		files = []string{"-"}
	}
	format, err := o.outputFormat()
	if err != nil {
		return err
	}
	jobs, err := o.jobs(files, format)
	if err != nil {
		return err
	}
	for _, j := range jobs {
		if j.out == "" && format != formatSVG && isTerminal(stdout) {
			return fmt.Errorf("the output is %s, and the standard output is a terminal. Give --output, or send the output to a file", strings.ToUpper(format))
		}
	}
	parse, render, err := o.zuzuOptions()
	if err != nil {
		return err
	}
	failed := false
	for _, j := range jobs {
		if err := o.render(ctx, j, format, parse, render, stdin, stdout, stderr); err != nil {
			failed = true
			_, _ = fmt.Fprintf(stderr, "Error: %s: %s\n", displayName(j.in), err)
		}
	}
	if failed {
		return errFailed
	}
	return nil
}

// outputFormat returns the format of --format, or else of the extension of
// --output, or else svg.
func (o *options) outputFormat() (string, error) {
	if o.format != "" {
		return o.format, nil
	}
	if o.output == "" || o.output == "-" {
		return formatSVG, nil
	}
	switch ext := strings.ToLower(filepath.Ext(o.output)); ext {
	case ".svg":
		return formatSVG, nil
	case ".png":
		return formatPNG, nil
	case ".pdf":
		return formatPDF, nil
	default:
		return "", fmt.Errorf("the extension %q of %s is not .svg, .png or .pdf. Give --format", ext, o.output)
	}
}

// jobs returns the output of each input: the file of --output, a file in
// the folder of --output-dir, or the standard output.
func (o *options) jobs(files []string, format string) ([]job, error) {
	switch {
	case o.output != "" && o.outputDir != "":
		return nil, errors.New("give --output or --output-dir, not both")
	case len(files) > 1 && o.outputDir == "":
		return nil, errors.New("several inputs need --output-dir")
	}
	stdinCount := 0
	for _, f := range files {
		if f == "-" {
			stdinCount++
		}
	}
	switch {
	case stdinCount > 1:
		return nil, errors.New("the standard input can be read only once")
	case stdinCount > 0 && o.outputDir != "":
		return nil, errors.New("the standard input has no name, so it cannot go in --output-dir. Give --output")
	}
	if o.outputDir == "" {
		out := o.output
		if out == "-" {
			out = ""
		}
		return []job{{in: files[0], out: out}}, nil
	}
	info, err := os.Stat(o.outputDir)
	switch {
	case err != nil:
		return nil, fmt.Errorf("reading the output folder: %w", err)
	case !info.IsDir():
		return nil, fmt.Errorf("the output folder %s is not a folder", o.outputDir)
	}
	jobs := make([]job, 0, len(files))
	seen := make(map[string]string, len(files))
	for _, f := range files {
		out := filepath.Join(o.outputDir, baseName(f)+"."+format)
		if other, ok := seen[out]; ok {
			return nil, fmt.Errorf("%s and %s both write %s", other, f, out)
		}
		seen[out] = f
		jobs = append(jobs, job{in: f, out: out})
	}
	return jobs, nil
}

// extensions are the extensions of the inputs, the longest first, and the
// dialect of each. A file with another extension, such as .json, takes the
// dialect that zuzu finds in its source.
var extensions = []struct {
	ext     string
	dialect zuzu.Dialect
}{
	{".vegalite.json", zuzu.VegaLite},
	{".vega.json", zuzu.Vega},
	{".vl.json", zuzu.VegaLite},
	{".vg.json", zuzu.Vega},
	{".mermaid", zuzu.Mermaid},
	{".mmd", zuzu.Mermaid},
	{".dot", zuzu.DOT},
	{".gv", zuzu.DOT},
}

// baseName returns the name of a file without its folder and without its
// extension, such as sales for sales.vl.json.
func baseName(file string) string {
	base := filepath.Base(file)
	lower := strings.ToLower(base)
	for _, e := range extensions {
		if strings.HasSuffix(lower, e.ext) && len(base) > len(e.ext) {
			return base[:len(base)-len(e.ext)]
		}
	}
	if ext := filepath.Ext(base); len(base) > len(ext) {
		return strings.TrimSuffix(base, ext)
	}
	return base
}

// fileDialect returns the dialect of --dialect, or else of the extension
// of a file, or 0 when zuzu finds the dialect in the source.
func (o *options) fileDialect(file string) zuzu.Dialect {
	switch o.dialect {
	case dialectVega:
		return zuzu.Vega
	case dialectVegaLite:
		return zuzu.VegaLite
	case dialectDOT:
		return zuzu.DOT
	case dialectMermaid:
		return zuzu.Mermaid
	}
	lower := strings.ToLower(file)
	for _, e := range extensions {
		if strings.HasSuffix(lower, e.ext) {
			return e.dialect
		}
	}
	return 0
}

// zuzuOptions returns the options of each parse and each render of the
// command line. Every bundled font, icon pack and layout engine is in the
// command, so that each input draws as the library can draw it.
func (o *options) zuzuOptions() ([]zuzu.Option, []zuzu.RenderOption, error) {
	parse := []zuzu.Option{
		zuzu.WithStrict(o.strict),
		zuzu.WithMath(math.Font()),
	}
	shared := []zuzu.SharedOption{
		zuzu.WithEmoji(emoji.Font()),
		zuzu.WithLookFont(theme.LookExcalidraw, excalifont.Font()),
		zuzu.WithLayoutEngine(elk.Layout()),
	}
	render := []zuzu.RenderOption{
		zuzu.WithIcons("mdi", mdi.Pack()),
		zuzu.WithIcons("fa", fa.Pack()),
		zuzu.WithIcons("carbon", carbon.Pack()),
		zuzu.WithIcons("k8s", k8s.Pack()),
	}
	if o.look != "" {
		shared = append(shared, zuzu.WithLook(theme.Look(o.look)))
	}
	if o.seed != 0 {
		shared = append(shared, zuzu.WithLookSeed(o.seed))
	}
	if o.layout != "" {
		shared = append(shared, zuzu.WithLayout(o.layout))
	}
	if o.pack {
		shared = append(shared, zuzu.WithPack(true))
	}
	if o.zeroLabel {
		shared = append(shared, zuzu.WithZeroLabel(true))
	}
	if f := bundledFont(o.font); f != nil {
		shared = append(shared, zuzu.WithFont(f))
	}
	switch {
	case o.fonts != "" && o.systemFonts:
		return nil, nil, errors.New("give --fonts or --system-fonts, not both")
	case o.fonts != "":
		if _, err := os.Stat(o.fonts); err != nil {
			return nil, nil, fmt.Errorf("reading the font folder: %w", err)
		}
		shared = append(shared, zuzu.WithFonts(os.DirFS(o.fonts)))
	case o.systemFonts:
		shared = append(shared, zuzu.WithFonts(system.Fonts()))
	}
	if o.mode == "dark" {
		render = append(render, zuzu.WithMode(theme.Dark))
	}
	if o.scheme != "" {
		s, ok := theme.Lookup(o.scheme)
		if !ok {
			return nil, nil, fmt.Errorf("the scheme %q does not exist. Try zuzu schemes", o.scheme)
		}
		render = append(render, zuzu.WithScheme(s))
	}
	if o.width < 0 || o.height < 0 {
		return nil, nil, errors.New("--width and --height cannot be negative")
	}
	if o.width > 0 || o.height > 0 {
		render = append(render, zuzu.WithSize(o.width, o.height))
	}
	switch {
	case o.scale < 0:
		return nil, nil, errors.New("--scale cannot be negative")
	case o.scale > 0:
		render = append(render, zuzu.WithScale(o.scale))
	}
	if o.background != "" {
		c, ok := zcolor.Parse(o.background)
		if !ok {
			return nil, nil, fmt.Errorf("the background %q is not a color of CSS", o.background)
		}
		render = append(render, zuzu.WithBackground(color.NRGBA{
			R: uint8(c.R), G: uint8(c.G), B: uint8(c.B), A: uint8(c.A*255 + 0.5),
		}))
	}
	// with no --tz, the library draws in the time zone of the system,
	// which $TZ can set (D27)
	if o.tz != "" {
		loc, err := time.LoadLocation(o.tz)
		if err != nil {
			return nil, nil, fmt.Errorf("reading the time zone: %w", err)
		}
		render = append(render, zuzu.WithLocation(loc))
	}
	for _, s := range shared {
		parse = append(parse, s)
		render = append(render, s)
	}
	return parse, render, nil
}

// bundledFont returns the bundled font of a value of --font, or nil for
// the default font, IBM Plex Sans.
func bundledFont(name string) *text.Fallback {
	switch name {
	case fontMono:
		return mono.Font()
	case fontHumanist:
		return humanist.Font()
	case fontSerif:
		return serif.Font()
	case fontRounded:
		return rounded.Font()
	}
	return nil
}

// render draws one input and writes its output.
func (o *options) render(ctx context.Context, j job, format string, parse []zuzu.Option, render []zuzu.RenderOption, stdin io.Reader, stdout, stderr io.Writer) error {
	src, err := readInput(j.in, stdin)
	if err != nil {
		return err
	}
	if d := o.fileDialect(j.in); d != 0 {
		parse = append(parse, zuzu.WithDialect(d))
	}
	c, report, err := zuzu.Parse(src, parse...)
	o.warn(stderr, j.in, report)
	if err != nil {
		return err
	}
	base := "."
	if j.in != "-" {
		base = filepath.Dir(j.in)
	}
	render = append(render, zuzu.WithLoader(o.loader(os.DirFS(base))))
	var b bytes.Buffer
	switch format {
	case formatPNG:
		img, r, err := c.Image(ctx, render...)
		o.warn(stderr, j.in, r)
		if err != nil {
			return err
		}
		if err := png.Encode(&b, img); err != nil {
			return fmt.Errorf("writing the PNG: %w", err)
		}
	case formatPDF:
		r, err := c.PDF(ctx, &b, render...)
		o.warn(stderr, j.in, r)
		if err != nil {
			return err
		}
	default:
		r, err := c.SVG(ctx, &b, render...)
		o.warn(stderr, j.in, r)
		if err != nil {
			return err
		}
	}
	if j.out == "" {
		_, err := stdout.Write(b.Bytes())
		return err
	}
	return writeFile(j.out, b.Bytes())
}

// warn writes each issue of a report, unless --quiet.
func (o *options) warn(stderr io.Writer, file string, report zuzu.Report) {
	if o.quiet {
		return
	}
	for _, issue := range report {
		_, _ = fmt.Fprintf(stderr, "Warning: %s: %s\n", displayName(file), issue.Error())
	}
}

// displayName returns the name of an input in a message.
func displayName(file string) string {
	if file == "-" {
		return "the standard input"
	}
	return file
}

// readInput reads a file, or the standard input for "-", up to
// maxInputSize.
func readInput(file string, stdin io.Reader) ([]byte, error) {
	r := stdin
	if file != "-" {
		f, err := os.Open(filepath.Clean(file))
		if err != nil {
			return nil, fmt.Errorf("reading the input: %w", err)
		}
		defer f.Close()
		r = f
	}
	src, err := io.ReadAll(io.LimitReader(r, maxInputSize+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("reading the input: %w", err)
	case len(src) > maxInputSize:
		return nil, fmt.Errorf("the input has more than %d bytes", maxInputSize)
	}
	return src, nil
}

// loader returns the loader of the data of a spec: a url with no scheme is
// a path in fsys, the folder of the input, and an http or https url loads
// only with --allow-http.
func (o *options) loader(fsys fs.FS) zuzu.Loader {
	files := zuzu.FSLoader(fsys)
	client := &http.Client{Timeout: httpTimeout}
	return zuzu.LoaderFunc(func(ctx context.Context, req zuzu.LoadRequest) (io.ReadCloser, error) {
		lower := strings.ToLower(req.URL)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			return files.Load(ctx, req)
		}
		if !o.allowHTTP {
			return nil, fmt.Errorf("loading %q: an http url needs --allow-http", req.URL)
		}
		hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
		if err != nil {
			return nil, fmt.Errorf("loading %q: %w", req.URL, err)
		}
		res, err := client.Do(hreq)
		if err != nil {
			return nil, fmt.Errorf("loading %q: %w", req.URL, err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("loading %q: the server answered %s", req.URL, res.Status)
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, maxHTTPSize+1))
		switch {
		case err != nil:
			return nil, fmt.Errorf("loading %q: %w", req.URL, err)
		case len(data) > maxHTTPSize:
			return nil, fmt.Errorf("loading %q: the file has more than %d bytes", req.URL, maxHTTPSize)
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	})
}

// writeFile writes data to a new file in the folder of path, and then
// renames it to path, so that an output that fails leaves no part of a
// file.
func writeFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("writing the output: %w", err)
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		// an output is a file that everyone can read, as the output of dot is
		err = os.Chmod(tmp, 0o644) //nolint:gosec // an output that everyone reads
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("writing the output: %w", err)
	}
	return nil
}

// isTerminal reports whether a reader or a writer is a terminal.
func isTerminal(v any) bool {
	f, ok := v.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
