# D65. The command zuzu draws a file as SVG, PNG or PDF

Status: Decided. Amends D24 and D39.

On 2026-12-18 the maintainers asked for a command line tool that draws each
kind of file that zuzu reads, Mermaid, DOT, Vega and Vega-Lite, as PNG, SVG
or PDF. The tool is a module of its own, it reads its command line with
`github.com/xo/ox`, and it has the shape of the command `transit` of
xo/transit (transit D149 and D152). The maintainers also asked for a formula
of Homebrew, and for workflows that publish the binaries in an apt and an rpm
repository, made with the usql peer, as usql publishes its own.

The maintainers decided:

1. The command is `cmd/zuzu`, the module `github.com/xo/zuzu/cmd/zuzu`, with
   its own `go.mod`. Only that module imports `github.com/xo/ox`, and
   `github.com/xo/ox/yaml` with `github.com/goccy/go-yaml` for the format
   YAML of its config file. The module that a user imports adds no package
   (D5).
2. The library gains `Chart.PDF`, which writes a PDF of one page at the size
   of the chart, with one point for each pixel of its SVG. The package `pdf`
   of okage draws the SVG of `Chart.SVG` with the fonts that `Chart.Image`
   draws with, and embeds the glyphs that a text uses, so the text of the PDF
   can be selected. `WithScale` changes nothing in a PDF. A chart with no
   width or no height gives the error `ErrEmptyPDF`. This amends D24.
3. The command holds every bundled font, icon pack and layout engine, so
   that each input draws as the library can draw it: IBM Plex Sans and the
   fonts of `text/mono`, `text/humanist`, `text/serif` and `text/rounded`,
   Noto Color Emoji, Excalifont, STIX Two Math, the packs `mdi`, `fa`,
   `carbon` and `k8s`, and the engine of ELK. The binary is about 60 MB, or
   23 MB in its archive.
4. The command holds the module of ELK, so it ships code under the EPL-2.0
   (D39 part 13). This amends D39, which kept ELK in a module apart so that
   a program ships it only by choice. The source of the module is public in
   this repository, and each archive and each package of the command holds
   the license files of each package in the binary, under its import path, in
   the folder `licenses`. The packages of apt and rpm name the licenses MIT
   and EPL-2.0.

## The shape of the command

```text
zuzu [flags] [FILE...]   draw each file, or the standard input
zuzu schemes             list the color schemes
zuzu --version           write "zuzu VERSION"
```

1. With no file, or with the file `-`, the command reads the standard input.
   One input writes to the standard output, or to the file of `-o, --output`.
   Several inputs need `--output-dir DIR`, and each input `NAME.EXT` writes
   `DIR/NAME.FORMAT`. The command never writes beside an input. It checks
   the command line and every path of an output before it draws anything,
   and it stops when two inputs write the same file.
2. `-f, --format` is `svg`, `png` or `pdf`. With no format, the extension of
   `--output` gives it, and else it is `svg`. A format wins over the
   extension. A PNG or a PDF to a terminal is an error.
3. `-d, --dialect` is `auto`, `vega`, `vega-lite`, `dot` or `mermaid`. With
   `auto`, the extension gives the dialect: `.vl.json` and `.vegalite.json`
   for Vega-Lite, `.vg.json` and `.vega.json` for Vega, `.dot` and `.gv` for
   DOT, and `.mmd` and `.mermaid` for Mermaid. Another file, and the
   standard input, take the dialect that `Parse` finds in the source.
4. The flags of the render are `-m, --mode`, `--scheme`, `--look`, `--seed`,
   `-w, --width`, `-H, --height`, `-s, --scale`, `-b, --background`,
   `--layout`, `--pack`, `--zero-label` (D66), `--font`, `--fonts DIR`,
   `--system-fonts` and `--tz`. Each one gives the option of the library of the same meaning. A
   flag that is not given gives no option, so the source decides, as a look
   or a layout of its own.
5. With no `--tz`, a date draws in the time zone of the system, which `TZ`
   can set, as the library does (D27).
6. A url of the data of a Vega spec is a path in the folder of the input, or
   in the current folder for the standard input, through `FSLoader`. An http
   or an https url loads only with `--allow-http`, in at most 30 seconds and
   64 MB.
7. `--strict` turns an unsupported feature into an error (D26). Else each
   issue of the report goes to the standard error as a warning, and
   `-q, --quiet` drops the warnings, never the errors.
8. An input that fails writes its error and the command goes on with the
   next input. The exit code is 0 when each input draws, and 1 when an input
   or the command line fails. An output goes to a new file that is renamed
   into place, so an output that fails leaves no part of a file.
9. The command reads `config.yaml`, or else `config.yml`, in the folder
   `zuzu` of the config folder of the user, such as
   `~/.config/zuzu/config.yaml`, as transit does. Each key is the name of a
   flag. `--config FILE`, or else `ZUZU_CONFIG`, names another file, which
   must exist. The command line wins over the file.

The shape came from a review of a first draft by Gemini 3.8 Flash and GPT-6
Astra on 2026-12-18, which "External review" in `docs/PLAN.md` records.
DeepSeek did not answer, because its account had no balance. The first draft
wrote each output beside its input and took a folder in `--output`. Both
models said to write to the standard output, as `dot` does, and to take a
folder only with a flag of its own. Both said that `-s` is the scale in
mmdc and in vl2png, and that `-w` and `-H` are the width and the height.
Astra said to check every path before the first render, to write each
output into place by a rename, and to make a PDF one page at the size of the
drawing in the first release.

## The release

1. `cmd/zuzu/build.sh` builds the command for one platform with
   `CGO_ENABLED=0` and packs `zuzu-VERSION-OS-ARCH.tar.bz2`, or `.zip` for
   windows, with the binary, the `LICENSE` of zuzu and the folder
   `licenses`. It is the script of transit, with that folder added.
2. The workflow `Release` runs on a pushed tag `vX.Y.Z` of the root module.
   It builds linux, darwin and windows on amd64 and arm64 on one runner, and
   attaches the archives to the release of the tag. If the release does not
   exist, the workflow makes it. The message of an annotated tag is its
   notes. A tag with no message, or with a message of one line, gets the
   notes that GitHub generates.
3. The workflows `APT`, `RPM` and `Homebrew` are the workflows of usql, with
   the name of the archive and of the binary of zuzu, and other minutes of
   cron. Each one runs every 12 hours, and does nothing when the repository
   or the formula is at the version of the latest published release, or when
   that release holds no archive of the command yet. The apt repository is
   at `apt.xoxo.sh`, and the rpm repository is at `rpm.xoxo.sh`. Each one is
   a bucket of Cloudflare R2 that the programs of xo other than usql share.
   A run writes and deletes only the packages of zuzu: the folder
   `pool/main/z/zuzu` of apt, and the rpm files whose names start with
   `zuzu-` and a digit. It never deletes a file of the index. It writes the
   index of every package in the bucket, with the origin `xo`. A run that
   ends while another program publishes can write an index that misses the
   new packages of that program. The next run of that program finds its
   version missing from the index, and publishes again. The packages and the
   index are signed with the key of the secret `APT_GPG_PRIVATE_KEY`. The
   workflow writes the public key as `zuzu.gpg` and as `xo.gpg`. A user
   installs `xo.gpg` once for every program of xo. The
   workflow `RPM` writes the address of the rpm repository in the file
   `zuzu.repo`. The workflow `Homebrew` rewrites the lines `url`
   and `sha256` of `Formula/zuzu.rb` in the tap xo/homebrew-xo with the
   secret `HOMEBREW_TOKEN`. The formula builds `cmd/zuzu` from the source
   archive of the tag.
4. `go install github.com/xo/zuzu/cmd/zuzu@VERSION` works as in transit
   D152. The `go.mod` of `cmd/zuzu` replaces zuzu and the module of ELK with
   the folders of the checkout. A release tags the root module `vX.Y.Z` and
   the module of ELK `elk/vX.Y.Z`. When the proxy serves both, the release
   drops the `replace` lines of `cmd/zuzu/go.mod`, requires those versions,
   runs `go mod tidy` with no workspace, commits `cmd/zuzu/go.mod` and
   `cmd/zuzu/go.sum` on a commit whose parent is the release commit, tags it
   `cmd/zuzu/vX.Y.Z`, and pushes only the tag.
5. The workflow `Test` lints, vets, builds and tests `cmd/zuzu` as it does
   the other modules.
