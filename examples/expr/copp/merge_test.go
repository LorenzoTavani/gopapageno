package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/LorenzoTavani/gopapageno"
	"github.com/LorenzoTavani/gopapageno/internal/treecheck"
)

// TestCyclicMerge checks the new cyclic algorithm on the files of
// TestTreesDoNotChange: the same tree and the same value as the algorithm of
// today with one thread, whatever the number of threads and the strategy.
func TestCyclicMerge(t *testing.T) {
	var inputs []treecheck.Input

	for _, name := range []string{"small.txt", "copp_example.txt", "copp_example_1MB.txt", "LeftAssoc.txt"} {
		source, err := os.ReadFile("../data/" + name)
		if err != nil {
			t.Logf("skipping %s: %v", name, err)
			continue
		}

		inputs = append(inputs, treecheck.Input{Name: "file " + name, Source: source})
	}

	value := func(root *gopapageno.Token) string {
		if v, ok := root.Value.(*int64); ok {
			return fmt.Sprint(*v)
		}
		return fmt.Sprintf("%T", root.Value)
	}

	treecheck.MergeMatchesReparse(t, NewLexer, NewGrammar, value, inputs,
		gopapageno.WithAverageTokenLength(2), gopapageno.WithParallelFactor(1))
}
