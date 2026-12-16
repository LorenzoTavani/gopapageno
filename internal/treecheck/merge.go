package treecheck

import (
	"context"
	"testing"

	"github.com/LorenzoTavani/gopapageno"
)

// Input is a source to parse, with a name for the messages.
type Input struct {
	Name   string
	Source []byte
}

// MergeMatchesReparse checks the new cyclic algorithm (gopapageno.CyclicMerge):
// for every input, with 1, 2, 3, 4 and 8 threads and every reduction strategy, it
// must build the tree that the algorithm of today (gopapageno.CyclicReparse)
// builds with one thread, and its root must have the same value, as value writes
// it. opts are added to the options of every run.
func MergeMatchesReparse(t *testing.T, newLexer func() *gopapageno.Lexer, newGrammar func() *gopapageno.Grammar,
	value func(*gopapageno.Token) string, inputs []Input, opts ...gopapageno.RunnerOpt) {
	t.Helper()

	parse := func(source []byte, threads int, strategy gopapageno.ReductionStrategy, algorithm gopapageno.CyclicAlgorithm) (*gopapageno.Token, error) {
		all := append([]gopapageno.RunnerOpt{
			gopapageno.WithConcurrency(threads),
			gopapageno.WithReductionStrategy(strategy),
			gopapageno.WithCyclicAlgorithm(algorithm),
		}, opts...)

		return gopapageno.NewRunner(newLexer(), newGrammar(), all...).Run(context.Background(), source)
	}

	strategies := []gopapageno.ReductionStrategy{gopapageno.ReductionSweep, gopapageno.ReductionParallel, gopapageno.ReductionMixed}

	for _, in := range inputs {
		ref, err := parse(in.Source, 1, gopapageno.ReductionSweep, gopapageno.CyclicReparse)
		if err != nil {
			t.Fatalf("%s, reference (reparse, one thread): %v", in.Name, err)
		}
		refDigest, refNodes := Digest(ref)
		refValue := value(ref)

		for _, strategy := range strategies {
			for _, threads := range []int{1, 2, 3, 4, 8} {
				root, err := parse(in.Source, threads, strategy, gopapageno.CyclicMerge)
				if err != nil {
					t.Errorf("%s, %s, %d threads: %v", in.Name, strategy, threads, err)
					continue
				}

				if digest, nodes := Digest(root); digest != refDigest {
					t.Errorf("%s, %s, %d threads: the tree is %s %d, the one of reparse with one thread is %s %d",
						in.Name, strategy, threads, digest, nodes, refDigest, refNodes)
				}

				if v := value(root); v != refValue {
					t.Errorf("%s, %s, %d threads: the value is %s, the one of reparse with one thread is %s",
						in.Name, strategy, threads, v, refValue)
				}
			}
		}
	}
}
