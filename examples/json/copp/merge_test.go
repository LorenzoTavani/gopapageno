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
// TestTreesDoNotChange: the same tree as the algorithm of today with one thread,
// whatever the number of threads and the strategy. The actions of json compute no
// value.
func TestCyclicMerge(t *testing.T) {
	var inputs []treecheck.Input

	for seed := int64(1); seed <= 5; seed++ {
		rng := rand.New(rand.NewSource(seed))

		var sb strings.Builder
		genObject(rng, 3, 200+rng.Intn(300), &sb)

		inputs = append(inputs, treecheck.Input{Name: fmt.Sprintf("random object %d", seed), Source: []byte(sb.String())})
	}

	pairs := make([]string, 7)
	for i := range pairs {
		pairs[i] = "\"k\": [1,\n2,\n3]"
	}
	inputs = append(inputs, treecheck.Input{Name: "seven pairs", Source: []byte("{" + strings.Join(pairs, ", ") + "}")})

	for _, name := range []string{"example.json", "emojis.json"} {
		source, err := os.ReadFile("../data/" + name)
		if err != nil {
			t.Logf("skipping %s: %v", name, err)
			continue
		}

		inputs = append(inputs, treecheck.Input{Name: "file " + name, Source: source})
	}

	noValue := func(*gopapageno.Token) string { return "-" }

	treecheck.MergeMatchesReparse(t, NewLexer, NewGrammar, noValue, inputs,
		gopapageno.WithAverageTokenLength(4), gopapageno.WithParallelFactor(1))
}
