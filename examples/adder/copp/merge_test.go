package main

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"

	"github.com/LorenzoTavani/gopapageno"
	"github.com/LorenzoTavani/gopapageno/internal/treecheck"
)

// TestCyclicMerge checks the new cyclic algorithm on the inputs of
// TestTreesDoNotChange: the same tree and the same value as the algorithm of
// today with one thread, whatever the number of threads and the strategy.
func TestCyclicMerge(t *testing.T) {
	var inputs []treecheck.Input

	for seed := int64(1); seed <= 5; seed++ {
		rng := rand.New(rand.NewSource(seed))

		var sb strings.Builder
		genE(rng, 3, 100+rng.Intn(300), &sb)

		inputs = append(inputs, treecheck.Input{Name: fmt.Sprintf("random sum %d", seed), Source: []byte(sb.String())})
	}

	for _, name := range []string{"small.txt", "1MB.txt"} {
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
