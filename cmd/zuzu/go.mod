module github.com/xo/zuzu/cmd/zuzu

go 1.27.3

require (
	github.com/xo/ox v0.10.2
	github.com/xo/ox/yaml v0.2.0
	github.com/xo/zuzu v0.14.3
	github.com/xo/zuzu/elk v0.14.3
)

require (
	github.com/goccy/go-yaml v1.19.2 // indirect
	github.com/xo/okage v0.26.3 // indirect
	golang.org/x/image v0.48.0 // indirect
)

// The tag holds the replace lines, so go install refuses it.
retract v0.14.3
