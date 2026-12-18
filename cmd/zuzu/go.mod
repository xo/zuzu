module github.com/xo/zuzu/cmd/zuzu

go 1.27.3

require (
	github.com/xo/ox v0.10.2
	github.com/xo/ox/yaml v0.2.0
	github.com/xo/zuzu v0.13.1
	github.com/xo/zuzu/elk v0.0.0
)

require (
	github.com/goccy/go-yaml v1.19.2 // indirect
	github.com/xo/okage v0.26.3 // indirect
	golang.org/x/image v0.48.0 // indirect
)

// A build in the repository uses the folders of zuzu and of its module of
// ELK. A release drops these lines on the commit of its tag
// cmd/zuzu/VERSION, so that go install works (D65).
replace github.com/xo/zuzu => ../..

replace github.com/xo/zuzu/elk => ../../elk
