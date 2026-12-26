module github.com/xo/zuzu/cmd/zuzu

go 1.27.3

toolchain go1.27.5

require (
	github.com/xo/ox v0.10.4
	github.com/xo/ox/yaml v0.2.0
	github.com/xo/zuzu v0.14.8
	github.com/xo/zuzu/elk v0.14.8
)

require (
	github.com/goccy/go-yaml v1.19.2 // indirect
	github.com/xo/okage v0.28.0 // indirect
	golang.org/x/image v0.48.0 // indirect
)

// The tag holds replace lines, so go install refuses it. Go reads
// this line from the newest version, so each release keeps it.
retract v0.14.3
