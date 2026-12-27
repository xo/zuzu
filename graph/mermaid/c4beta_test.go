package mermaid

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/xo/zuzu/graph"
)

// c4bGraph reads a c4-beta diagram and compiles it.
func c4bGraph(t *testing.T, src string, strict bool) (*graph.Graph, []string, error) {
	t.Helper()
	d, err := Read(src)
	if err != nil {
		return nil, nil, err
	}
	g, report, err := Graph(d, strict)
	if err != nil {
		return nil, nil, err
	}
	if _, err := graph.Compile(g); err != nil {
		t.Fatalf("compile: %v", err)
	}
	var issues []string
	for _, i := range report {
		issues = append(issues, i.Path+": "+i.Message)
	}
	return g, issues, nil
}

func TestC4Beta(t *testing.T) {
	t.Parallel()
	g, _, err := c4bGraph(t, `c4-beta dynamic
title Sign in %% a comment
accDescr: How a person signs in
direction LR
style external stroke:#123456
style store shape:cylinder, fill:#ffffff
style async line:dashed
1: user --> app : "Signs \"in\"" "HTTPS" :::async
person user "User" "A customer" :::external
softwareSystem shop "Shop" {
  container app 'App' "" "Go"
  container db "Data" :::store
}
deploymentNode eu "Europe" "" "Linux" instances "3"
app <-- db
app <--> shop
user --- eu
`, true)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if g.Title != "Sign in" || g.Direction != graph.LR || !strings.Contains(g.Description, "How a person signs in") {
		t.Errorf("expected the title, the direction and the description, got %q %q %q", g.Title, g.Direction, g.Description)
	}
	var nodes []string
	for _, n := range g.Nodes[:3] {
		nodes = append(nodes, n.ID+" "+n.Shape+" "+n.Cluster+" "+strings.ReplaceAll(n.Label, "\n", "|"))
	}
	exp := []string{"user person  User|[Person]|A customer", "app rounded shop App|[Container: Go]", "db cylinder shop Data|[Container]"}
	if !slices.Equal(nodes, exp) {
		t.Errorf("expected the nodes %q, got %q", exp, nodes)
	}
	if n := g.Nodes[0]; !n.Muted || n.Category != 0 || n.Style["stroke"] == "" || !n.Runs[0].Bold || n.Runs[2].Bold {
		t.Errorf("expected a muted person with its name in bold, got %+v", n)
	}
	var clusters []string
	for _, c := range g.Clusters {
		clusters = append(clusters, c.ID+" "+strings.ReplaceAll(c.Label, "\n", "|")+" "+c.Style["strokeDash"])
	}
	if exp := []string{"shop Shop 4,3", "eu Europe|[Linux] x3 "}; !slices.Equal(clusters, exp) {
		t.Errorf("expected the boundaries %q, got %q", exp, clusters)
	}
	var edges []string
	for _, e := range g.Edges {
		edges = append(edges, strings.Join([]string{e.Source, e.Target, e.Head, e.Tail, strings.ReplaceAll(e.Label, "\n", "|"), e.Style["strokeDash"]}, " "))
	}
	if exp := []string{`user app   1. Signs "in"|[HTTPS] 4,3`, "db app    ", "app shop  normal  ", "user eu none   "}; !slices.Equal(edges, exp) {
		t.Errorf("expected the relations %q, got %q", exp, edges)
	}
	var legend []string
	for _, l := range g.Legend {
		legend = append(legend, l.Label)
	}
	if exp := []string{"External Person", "Container", "external", "store"}; !slices.Equal(legend, exp) {
		t.Errorf("expected the legend %q, got %q", exp, legend)
	}
}

func TestC4BetaSettings(t *testing.T) {
	t.Parallel()
	const body = "---\nc4-beta\nlegend off\nperson p \"P\"\ncontainer c \"C\" \"\" \"Go\"\n"
	tests := []struct{ config, exp string }{
		{"showStereotypes: false", "P;C|[Go]"},
		{"hideStereotypes: [person]", "P;C|[Container: Go]"},
		{"hideStereotypes:\n    - 'container'\n    - person", "P;C|[Go]"},
	}
	for _, test := range tests {
		g, _, err := c4bGraph(t, "---\nconfig:\n  c4beta:\n    "+test.config+"\n"+body, true)
		if err != nil {
			t.Errorf("%s: expected no error, got: %v", test.config, err)
			continue
		}
		if s := strings.ReplaceAll(g.Nodes[0].Label+";"+g.Nodes[1].Label, "\n", "|"); s != test.exp || g.Legend != nil {
			t.Errorf("%s: expected %q and no legend, got %q %v", test.config, test.exp, s, g.Legend)
		}
	}
}

func TestC4BetaIssues(t *testing.T) {
	t.Parallel()
	tests := []struct{ body, exp string }{
		{"person p \"P\" \"\" \"Go\"", "line 2: the technology of p, which is a person"},
		{"container c \"C\" instances \"2\"", "line 2: the instances of c, which is not a deploymentNode"},
		{"person a \"A\"\n2: a --> a", "line 3: the step 2 outside a dynamic diagram"},
		{"style person fill:nocolor", "line 2: the style fill:nocolor"},
		{"style person shape:star", "line 2: the style shape:star"},
		{"style person fill:!", `line 2: the statement "style person fill:!"`},
	}
	for _, test := range tests {
		_, issues, err := c4bGraph(t, "c4-beta\n"+test.body+"\n", false)
		if err != nil || !slices.Equal(issues, []string{test.exp}) {
			t.Errorf("%q: expected the issue %q, got %q %v", test.body, test.exp, issues, err)
		}
	}
}

func TestC4BetaErrors(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		"landscape", "\nsystem s \"S\"", "\nperson p", "\nperson p \"P\"\nperson p \"Q\"",
		"\nperson p \"P\"\np --> ghost", "\nperson p \"P\"\np --> p \"no colon\"",
		"\ngroup g \"G\" { person p \"P\" }", "\ngroup g \"G\"\n{\n}", "\ngroup g \"G\" {",
		"\ngroup g \"G\" {\ndirection LR\n}", "\ncontainer title \"T\"", "\n}", "\ndirection XX", "\nlegend maybe",
		"\ndeploymentNode n \"N\" instances 3", "\nstyle person", "\nperson p \"P", "\naccDescr {\nno end",
	} {
		if _, _, err := c4bGraph(t, "c4-beta "+body+"\n", false); !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: expected ErrSyntax, got: %v", body, err)
		}
	}
}
