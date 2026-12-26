// Command zuzu draws a chart or a diagram of Mermaid, DOT, Vega or
// Vega-Lite as SVG, PNG or PDF, with the library zuzu (D65):
//
//	zuzu [flags] [FILE...]
//	zuzu schemes
//
// With no file, or with the file "-", the command reads the standard input,
// and it writes one input to the standard output or to the file of
// --output. Several inputs need --output-dir.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/xo/ox"
	// The blank import gives the format YAML of config.yaml.
	_ "github.com/xo/ox/yaml"

	"github.com/xo/zuzu/theme"
)

// These variables are set at build time, with -ldflags. When a build does
// not set version, as go install does not, ox replaces the placeholder
// 0.0.0-dev with the version of the module in the build info.
var (
	name    = "zuzu"
	version = "0.0.0-dev"
)

// The values of --format.
const (
	formatSVG = "svg"
	formatPNG = "png"
	formatPDF = "pdf"
)

// The values of --dialect.
const (
	dialectAuto     = "auto"
	dialectVega     = "vega"
	dialectVegaLite = "vega-lite"
	dialectDOT      = "dot"
	dialectMermaid  = "mermaid"
)

// The values of --font.
const (
	fontSans     = "sans"
	fontMono     = "mono"
	fontHumanist = "humanist"
	fontSerif    = "serif"
	fontRounded  = "rounded"
)

// configPath returns the path of the config file of the command:
// config.yaml, or else config.yml, in the folder zuzu of the config folder
// of the user, such as ~/.config/zuzu/config.yaml. It returns config.yaml
// when neither file exists, and "" when the user has no config folder. A
// test replaces it.
var configPath = func() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return configIn(filepath.Join(dir, "zuzu"))
}

// configIn returns the path of config.yaml in dir, or of config.yml when
// only that file exists.
func configIn(dir string) string {
	if yml := filepath.Join(dir, "config.yml"); !exists(filepath.Join(dir, "config.yaml")) && exists(yml) {
		return yml
	}
	return filepath.Join(dir, "config.yaml")
}

// exists reports whether a file exists.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt) //nolint:forbidigo // main owns the context of the program.
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// options is the flags of the command.
type options struct {
	format      string
	output      string
	outputDir   string
	dialect     string
	mode        string
	scheme      string
	look        string
	seed        int64
	width       float64
	height      float64
	scale       float64
	background  string
	layout      string
	pack        bool
	zeroLabel   bool
	font        string
	fonts       string
	systemFonts bool
	tz          string
	strict      bool
	quiet       bool
	allowHTTP   bool
}

// run runs the command with its arguments, writes an error to stderr, and
// returns the exit code: 0 when each input draws, and 1 when an input or
// the command line fails.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var o options
	err := ox.RunError(
		ctx,
		ox.Usage(name, "draw a chart or a diagram of Mermaid, DOT, Vega or Vega-Lite as SVG, PNG or PDF"),
		ox.VersionString(version),
		ox.Defaults(
			ox.Spec("[flags] [FILE...]"),
			ox.Example(strings.Join([]string{
				"  zuzu flow.mmd > flow.svg",
				"  zuzu -o flow.png flow.mmd",
				"  zuzu -f pdf -m dark --scheme dracula -o graph.pdf graph.dot",
				"  zuzu --output-dir out -f png *.mmd *.vl.json",
				"  echo 'digraph { a -> b }' | zuzu -f png -s 2 > ab.png",
				"  zuzu --look excalidraw -o sketch.svg flow.mmd",
			}, "\n")),
		),
		ox.Pipe(stdin, stdout, stderr),
		ox.Args(args...),
		configFiles(),
		ox.Flags().
			String("format", "the output: svg, png or pdf (default: from the extension of --output, else svg)", ox.Short("f"), ox.Valid(formatSVG, formatPNG, formatPDF), ox.Bind(&o.format)).
			String("output", "the output file, or - for the standard output (default: the standard output)", ox.Short("o"), ox.Spec("FILE"), ox.Bind(&o.output)).
			String("output-dir", "the folder of the outputs, one NAME.FORMAT for each input FILE", ox.Spec("DIR"), ox.Bind(&o.outputDir)).
			String("dialect", "the language of the input: auto, vega, vega-lite, dot or mermaid", ox.Short("d"), ox.Default(dialectAuto), ox.Valid(dialectAuto, dialectVega, dialectVegaLite, dialectDOT, dialectMermaid), ox.Bind(&o.dialect)).
			String("mode", "the mode of the theme: light or dark", ox.Short("m"), ox.Default("light"), ox.Valid("light", "dark"), ox.Bind(&o.mode)).
			String("scheme", "the color scheme. Try zuzu schemes", ox.Spec("NAME"), ox.Bind(&o.scheme)).
			String("look", "the look: standard, or excalidraw, drawn by hand (default: as the input asks)", ox.Valid(string(theme.LookStandard), string(theme.LookExcalidraw)), ox.Bind(&o.look)).
			Int64("seed", "the seed of a look drawn by hand (default: as the input asks)", ox.Bind(&o.seed)).
			Float64("width", "the width to fit the drawing in, in pixels", ox.Short("w"), ox.Bind(&o.width)).
			Float64("height", "the height to fit the drawing in, in pixels", ox.Short("H"), ox.Bind(&o.height)).
			Float64("scale", "the pixels of a PNG for each pixel of the drawing (default: 1)", ox.Short("s"), ox.Bind(&o.scale)).
			String("background", "the color of the background, such as white or #1e1e2e", ox.Short("b"), ox.Spec("COLOR"), ox.Bind(&o.background)).
			String("layout", "the layout of a diagram: layered, dagre, elk, or a layout of ELK such as elk.force", ox.Spec("NAME"), ox.Bind(&o.layout)).
			Bool("pack", "pack the parts of a diagram that no edge joins", ox.Bind(&o.pack)).
			Bool("zero-label", "label zero on each axis that crosses it (default: as the input asks)", ox.Bind(&o.zeroLabel)).
			String("font", "the font: sans, mono, humanist, serif or rounded", ox.Valid(fontSans, fontMono, fontHumanist, fontSerif, fontRounded), ox.Bind(&o.font)).
			String("fonts", "a folder of font files that a text can name", ox.Spec("DIR"), ox.Bind(&o.fonts)).
			Bool("system-fonts", "let a text name the fonts of the system", ox.Bind(&o.systemFonts)).
			String("tz", "the time zone of the dates, such as America/New_York or UTC (default: the time zone of the system)", ox.Spec("ZONE"), ox.Bind(&o.tz)).
			Bool("strict", "stop at a feature that zuzu does not draw", ox.Bind(&o.strict)).
			Bool("quiet", "do not write the warnings", ox.Short("q"), ox.Bind(&o.quiet)).
			Bool("allow-http", "let a Vega spec load data from an http or https url", ox.Bind(&o.allowHTTP)).
			String("config", "the config file, which must exist (default: config.yaml in the config folder of zuzu)", ox.Spec("FILE"), ox.ConfigFlag(), ox.EnvVar("ZUZU_CONFIG")).
			// with a subcommand, ox gives the version as a command, and
			// this flag keeps --version too, which build.sh checks
			Bool("version", "show version, then exit", ox.Short("v"), ox.Special("hook:version")),
		ox.Exec(func(ctx context.Context, files []string) error {
			return o.renderFiles(ctx, files, stdin, stdout, stderr)
		}),
		ox.Sub(
			ox.Usage("schemes", "list the color schemes"),
			ox.ValidArgs(0, 0),
			ox.Exec(func() error {
				for _, s := range theme.Schemes() {
					if _, err := fmt.Fprintln(stdout, s); err != nil {
						return err
					}
				}
				return nil
			}),
		),
	)
	switch {
	case errors.Is(err, errFailed):
		return 1
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "Error: %s\n", err)
		return 1
	}
	return 0
}

// configFiles returns the option that reads the config file of the
// command. Each key of the file is the name of a flag, such as scheme or
// mode. The command line wins over the file, and the file wins over the
// defaults. A file that does not exist gives the defaults.
func configFiles() ox.Option {
	var paths []string
	if p := configPath(); p != "" {
		paths = append(paths, p)
	}
	return ox.ConfigFiles(paths...)
}
