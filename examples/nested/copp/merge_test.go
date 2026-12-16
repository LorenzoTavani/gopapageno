package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/LorenzoTavani/gopapageno"
	"github.com/LorenzoTavani/gopapageno/internal/treecheck"
)

// TestCyclicMerge checks the new cyclic algorithm: with more than one thread it
// parses the inputs of TestKnownIssueC13, which the algorithm of today cannot
// parse, and builds the tree and the value that the algorithm of today builds with
// one thread.
func TestCyclicMerge(t *testing.T) {
	example, err := os.ReadFile("../data/example.txt")
	if err != nil {
		t.Fatal(err)
	}

	inputs := []treecheck.Input{{Name: "example.txt", Source: example}}
	for _, c := range []struct {
		n    int
		at   cut
		name string
	}{
		{8, cutAfterOperator, "8 terms, cut after the operator"},
		{3000, cutAfterOperator, "3000 terms, cut after the operator"},
		{3000, cutBeforeTimes, "3000 terms, cut before the *"},
	} {
		source, _ := sum(c.n, c.at)
		inputs = append(inputs, treecheck.Input{Name: c.name, Source: []byte(source)})
	}

	value := func(root *gopapageno.Token) string {
		return fmt.Sprint(root.Value)
	}

	treecheck.MergeMatchesReparse(t, NewLexer, NewGrammar, value, inputs,
		gopapageno.WithAverageTokenLength(2), gopapageno.WithParallelFactor(0.5))
}
