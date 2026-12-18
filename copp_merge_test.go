package gopapageno

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestFoldDoubledSuffix checks the truncation of the new cyclic algorithm
// (section 11 of the specification) on the grammar of examples/nested/copp,
// E : (V TIMES OPERATOR)+ V, whose doubled prefix is V TIMES OPERATOR V TIMES OPERATOR.
func TestFoldDoubledSuffix(t *testing.T) {
	const (
		E     = TokenType(1)
		V     = TokenType(3)
		OP    = TokenType(32770)
		TIMES = TokenType(32771)
	)

	// call records a call of the semantic action.
	type call struct {
		rule  uint16
		flags RuleFlags
		lhs   *Token
		rhs   []*Token
	}

	var calls []call

	g := &Grammar{
		MaxPrefixLength:    6,
		CompressedPrefixes: prefixesOfNested,
		Func: func(rule uint16, flags RuleFlags, lhs *Token, rhs []*Token, thread int) {
			// rhs is copied: the slice may be reused after the call.
			calls = append(calls, call{rule, flags, lhs, append([]*Token(nil), rhs...)})
		},
	}

	// fold runs the truncation of a worker with a pool of its own.
	fold := func(alpha []*Token) ([]*Token, bool) {
		w := &mergeWorker{g: g, ntPool: NewPool[Token](1)}
		return w.foldDoubledSuffix(alpha)
	}

	// sameTokens tells whether got and want hold the same tokens, not just equal ones.
	sameTokens := func(got, want []*Token) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	// The second worker of "... 7 *+=+= 8 *+=+= 9 *+=+= ..." cut after the 7 starts
	// inside the cycle: it pushes the first * as fictitious, so alpha begins with
	// the operator after it. Only the doubled suffix is folded; the operator stays
	// in front of it.
	t.Run("a fragment in front of the doubled suffix", func(t *testing.T) {
		calls = nil

		o7 := &Token{Type: OP}
		v8, x8, o8 := &Token{Type: V}, &Token{Type: TIMES}, &Token{Type: OP}
		v9, x9, o9 := &Token{Type: V}, &Token{Type: TIMES}, &Token{Type: OP}

		got, folded := fold([]*Token{o7, v8, x8, o8, v9, x9, o9})

		if !folded || !sameTokens(got, []*Token{o7, v8, x9, o9}) {
			t.Fatalf("got %v, %t; want o7 v8 x9 o9, true", got, folded)
		}
		if len(calls) != 1 {
			t.Fatalf("the action was called %d times, want 1", len(calls))
		}

		c := calls[0]
		if c.rule != 1 || c.flags != RuleCyclic || c.lhs.Type != E || !sameTokens(c.rhs, []*Token{v8, x8, o8, v9}) {
			t.Errorf("the action was called with rule %d, flags %v, lhs %d, rhs %v; want 1, RuleCyclic, E, v8 x8 o8 v9",
				c.rule, c.flags, c.lhs.Type, c.rhs)
		}
		if v8.Parent != c.lhs {
			t.Errorf("v8 does not stand for the node of the cycle")
		}
	})

	// One repetition earlier the same worker has o7 v8 x8 o8: the cycle is not
	// doubled yet, so nothing is folded and the action is not called.
	t.Run("no doubled suffix", func(t *testing.T) {
		calls = nil

		o7 := &Token{Type: OP}
		v8, x8, o8 := &Token{Type: V}, &Token{Type: TIMES}, &Token{Type: OP}

		got, folded := fold([]*Token{o7, v8, x8, o8})

		if folded || !sameTokens(got, []*Token{o7, v8, x8, o8}) {
			t.Errorf("got %v, %t; want o7 v8 x8 o8, false", got, folded)
		}
		if len(calls) != 0 {
			t.Errorf("the action was called %d times, want 0", len(calls))
		}
		if v8.Parent != nil {
			t.Errorf("v8 stands for a node, but nothing was folded")
		}
	})

	// In the recombination the jump can bring the node of the cycle of the right
	// worker next to the node of the left one: v1 stands for the left node, v8 for
	// the right one. The action appends to the left node and joins the right one.
	t.Run("a node of the left and a node of the right", func(t *testing.T) {
		calls = nil

		left, right := &Token{Type: E}, &Token{Type: E}
		v1, x1, o1 := &Token{Type: V, Parent: left}, &Token{Type: TIMES}, &Token{Type: OP}
		v8, x8, o8 := &Token{Type: V, Parent: right}, &Token{Type: TIMES}, &Token{Type: OP}

		got, folded := fold([]*Token{v1, x1, o1, v8, x8, o8})

		if !folded || !sameTokens(got, []*Token{v1, x8, o8}) {
			t.Fatalf("got %v, %t; want v1 x8 o8, true", got, folded)
		}
		if len(calls) != 1 {
			t.Fatalf("the action was called %d times, want 1", len(calls))
		}

		c := calls[0]
		if c.flags != RuleAppend|RuleCombine || c.lhs != left || !sameTokens(c.rhs, []*Token{v1, x1, o1, right}) {
			t.Errorf("the action was called with flags %v, lhs %p, rhs %v; want RuleAppend|RuleCombine, left, v1 x1 o1 right",
				c.flags, c.lhs, c.rhs)
		}
	})

}

// TestMergeWorker checks the worker of the new cyclic algorithm against the hand
// traces of the specification: for every chunk, the last row of its trace.
func TestMergeWorker(t *testing.T) {
	cases := []struct {
		name      string
		grammar   *Grammar
		names     map[TokenType]string
		first     bool
		chunk     string
		lookahead string
		stack     string
		state     string
		stop      mergeStop
	}{
		// Section 9: nested, eight terms cut after the operator that follows the 6.
		{
			"nested, first chunk", nestedGrammar(), nestedNames, true,
			"n1 ×1 o1 n2 ×2 o2 n3 ×3 o3 n4 ×4 o4 n5 ×5 o5 n6 ×6 o6", "n7",
			"# [×₁…o₆,⟨V, ε⟩]", "⟨V×o, V×o⟩", stopPushDeferred,
		},
		{
			"nested, second chunk", nestedGrammar(), nestedNames, false,
			"n7 ×7 o7 n8", "#",
			"n₇ [×₇…o₇,⟨ε, ε⟩]ᶠ", "⟨V, o⟩", stopPopPending,
		},
		// The same input cut before the * that follows the 6: the second chunk starts
		// with ≐ with its bottom, so the operator is pushed as fictitious.
		{
			"nested cut before the *, first chunk", nestedGrammar(), nestedNames, true,
			"n1 ×1 o1 n2 ×2 o2 n3 ×3 o3 n4 ×4 o4 n5 ×5 o5 n6", "×6",
			"# [×₁…o₅,⟨V, ε⟩]", "⟨V, V×o⟩", stopShiftDeferred,
		},
		{
			"nested cut before the *, second chunk", nestedGrammar(), nestedNames, false,
			"×6 o6 n7 ×7 o7 n8", "#",
			"×₆ [o₆…o₇,⟨ε, ε⟩]ᶠ", "⟨V, V×o⟩", stopPopPending,
		},
		// Section 10: {"a": [1, 2], "b": 3, "c": [4, 5]} in three chunks.
		{
			"json W1", jsonGrammar(), jsonNames, true,
			"{0 s1 :2 [3 n4 ,5", "n6",
			"# [{₀,⟨ε, ε⟩] [s₁…:₂,⟨{, ε⟩] [[₃,⟨s:, {⟩] [,₅,⟨V, [⟩]", "⟨V,, [⟩", stopPushDeferred,
		},
		{
			"json W2", jsonGrammar(), jsonNames, false,
			"n6 ]7 ,8 s9 :10 n11 ,12 s13 :14 [15 n16", ",17",
			"n₆ []₇,⟨ε, ε⟩]ᶠ [,₈…,₁₂,⟨ε, ε⟩]ᶠ [s₁₃…:₁₄,⟨P,, ε⟩] [[₁₅,⟨s:, P,⟩]", "⟨V, [⟩", stopPushDeferred,
		},
		{
			"json W3", jsonGrammar(), jsonNames, false,
			",17 n18 ]19 }20", "#",
			",₁₇ []₁₉,⟨V, ε⟩]ᶠ [}₂₀,⟨ε, ε⟩]ᶠ", "⟨ε, ε⟩", stopPopPending,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tokenStacks := NewPool(2, WithConstructor(newStack[*Token]))
			itemStacks := NewPool(1, WithConstructor(newStack[coppItemState]))
			s := newMergeStack(tokenStacks, itemStacks)

			w := &mergeWorker{g: c.grammar, ntPool: NewPool[Token](64)}
			lookahead := chunk(c.names, c.lookahead).Get()

			if err := w.parse(s, chunk(c.names, c.chunk), c.first, lookahead); err != nil {
				t.Fatal(err)
			}

			stack, state := traceOf(s, c.names)
			if stack != c.stack || state != c.state || s.stop != c.stop {
				t.Errorf("got %s | %s, stop %d\nwant %s | %s, stop %d", stack, state, s.stop, c.stack, c.state, c.stop)
			}
		})
	}
}

// TestMergeWorkerSingleChunk checks that a single worker parses the whole input and
// builds the tree of the specification, folding the cycles on the way.
func TestMergeWorkerSingleChunk(t *testing.T) {
	cases := []struct {
		name    string
		grammar *Grammar
		names   map[TokenType]string
		chunk   string
		tree    string
	}{
		{
			"nested, eight terms", nestedGrammar(), nestedNames,
			"n1 ×1 o1 n2 ×2 o2 n3 ×3 o3 n4 ×4 o4 n5 ×5 o5 n6 ×6 o6 n7 ×7 o7 n8",
			"E(V(n₁) ×₁ o₁ V(n₂) ×₂ o₂ V(n₃) ×₃ o₃ V(n₄) ×₄ o₄ V(n₅) ×₅ o₅ V(n₆) ×₆ o₆ V(n₇) ×₇ o₇ V(n₈))",
		},
		{
			"json, section 10", jsonGrammar(), jsonNames,
			"{0 s1 :2 [3 n4 ,5 n6 ]7 ,8 s9 :10 n11 ,12 s13 :14 [15 n16 ,17 n18 ]19 }20",
			"V({₀ M(P(s₁ :₂ V([₃ L(V(n₄) ,₅ V(n₆)) ]₇)) ,₈ P(s₉ :₁₀ V(n₁₁)) ,₁₂ P(s₁₃ :₁₄ V([₁₅ L(V(n₁₆) ,₁₇ V(n₁₈)) ]₁₉))) }₂₀)",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tokenStacks := NewPool(2, WithConstructor(newStack[*Token]))
			itemStacks := NewPool(1, WithConstructor(newStack[coppItemState]))
			s := newMergeStack(tokenStacks, itemStacks)

			w := &mergeWorker{g: c.grammar, ntPool: NewPool[Token](64)}

			if err := w.parse(s, chunk(c.names, c.chunk), true, &Token{Type: TokenTerm}); err != nil {
				t.Fatal(err)
			}
			if s.stop != stopAccepted || !s.alphaIsNonterminal() {
				stack, state := traceOf(s, c.names)
				t.Fatalf("the input is not accepted: %s | %s, stop %d", stack, state, s.stop)
			}

			if tree := treeOf(s.alpha()[0], c.names); tree != c.tree {
				t.Errorf("got  %s\nwant %s", tree, c.tree)
			}
		})
	}
}

// TestMergePieces checks how the recombination reads the stack of the next chunk
// (section 11 of the specification): the run of an element is in the state saved
// by the element above it, in the window of β when that state starts with a node.
func TestMergePieces(t *testing.T) {
	g := jsonGrammar()

	_, w2 := parseChunk(t, g, jsonNames, 1, false, "n6 ]7 ,8 s9 :10 n11 ,12 s13 :14 [15 n16", ",17")
	_, w3 := parseChunk(t, g, jsonNames, 2, false, ",17 n18 ]19 }20", "#")

	check := func(t *testing.T, s *mergeStack, want []string, wantSubtree string) {
		t.Helper()

		pieces, subtree := mergePieces(s)

		var got []string
		for _, p := range pieces {
			got = append(got, pieceOf(p, jsonNames))
		}

		gotSubtree := "none"
		if subtree != nil {
			gotSubtree = jsonNames[subtree.Type]
		}

		if strings.Join(got, " | ") != strings.Join(want, " | ") || gotSubtree != wantSubtree {
			t.Errorf("got  %s, node %s\nwant %s, node %s",
				strings.Join(got, " | "), gotSubtree, strings.Join(want, " | "), wantSubtree)
		}
	}

	t.Run("json W2", func(t *testing.T) {
		check(t, w2, []string{
			"n₆ rest ε",
			"]₇ rest ε",
			",₈…,₁₂ rest P ,₁₂",
			"s₁₃…:₁₄ run s₁₃ :₁₄",
			"[₁₅ run [₁₅",
		}, "V")
	})

	t.Run("json R3, with the node of the pair c in the state of }", func(t *testing.T) {
		w, s := parseChunk(t, g, jsonNames, 1, false, "n6 ]7 ,8 s9 :10 n11 ,12 s13 :14 [15 n16", ",17")
		if err := w.combine(s, w3); err != nil {
			t.Fatal(err)
		}

		check(t, s, []string{
			"n₆ rest ε",
			"]₇ rest ε",
			",₈…,₁₂ rest P ,₁₂",
			"P then }₂₀ rest ε",
		}, "none")
	})
}

// TestMergeCombine checks the recombinations of section 10 of the specification
// against the last rows of their traces, and the tree they build.
func TestMergeCombine(t *testing.T) {
	const tree = "V({₀ M(P(s₁ :₂ V([₃ L(V(n₄) ,₅ V(n₆)) ]₇)) ,₈ P(s₉ :₁₀ V(n₁₁)) ,₁₂ P(s₁₃ :₁₄ V([₁₅ L(V(n₁₆) ,₁₇ V(n₁₈)) ]₁₉))) }₂₀)"

	g := jsonGrammar()
	chunks := func(t *testing.T) (w1 *mergeWorker, s1 *mergeStack, w2 *mergeWorker, s2, s3 *mergeStack) {
		w1, s1 = parseChunk(t, g, jsonNames, 0, true, "{0 s1 :2 [3 n4 ,5", "n6")
		w2, s2 = parseChunk(t, g, jsonNames, 1, false, "n6 ]7 ,8 s9 :10 n11 ,12 s13 :14 [15 n16", ",17")
		_, s3 = parseChunk(t, g, jsonNames, 2, false, ",17 n18 ]19 }20", "#")
		return
	}

	expect := func(t *testing.T, s *mergeStack, stack, state string, stop mergeStop) {
		t.Helper()
		gotStack, gotState := traceOf(s, jsonNames)
		if gotStack != stack || gotState != state || s.stop != stop {
			t.Errorf("got %s | %s, stop %d\nwant %s | %s, stop %d", gotStack, gotState, s.stop, stack, state, stop)
		}
	}

	accepted := func(t *testing.T, s *mergeStack) {
		t.Helper()
		if s.stop != stopAccepted || !s.alphaIsNonterminal() {
			stack, state := traceOf(s, jsonNames)
			t.Fatalf("the input is not accepted: %s | %s, stop %d", stack, state, s.stop)
		}
		if got := treeOf(s.alpha()[0], jsonNames); got != tree {
			t.Errorf("got  %s\nwant %s", got, tree)
		}
	}

	t.Run("left to right: R1 = W1 + W2, R2 = R1 + W3", func(t *testing.T) {
		w1, s1, _, s2, s3 := chunks(t)

		if err := w1.combine(s1, s2); err != nil {
			t.Fatal(err)
		}
		expect(t, s1, "# [{₀,⟨ε, ε⟩] [,₈…,₁₂,⟨P, {⟩] [s₁₃…:₁₄,⟨P,, {⟩] [[₁₅,⟨s:, P,⟩]", "⟨V, [⟩", stopPushDeferred)

		if err := w1.combine(s1, s3); err != nil {
			t.Fatal(err)
		}
		accepted(t, s1)
	})

	t.Run("as a tree: R3 = W2 + W3, R4 = W1 + R3", func(t *testing.T) {
		w1, s1, w2, s2, s3 := chunks(t)

		if err := w2.combine(s2, s3); err != nil {
			t.Fatal(err)
		}
		expect(t, s2, "n₆ []₇,⟨ε, ε⟩]ᶠ [,₈…,₁₂,⟨ε, ε⟩]ᶠ [}₂₀,⟨P, P,⟩]ᶠ", "⟨ε, ε⟩", stopPopPending)

		if err := w1.combine(s1, s2); err != nil {
			t.Fatal(err)
		}
		accepted(t, s1)
	})
}

// TestMergeTrees checks that the tree does not depend on where the input is cut,
// nor on the order of the recombinations, against the tree of a single worker.
// The chunks are separated by |; the lookahead of a chunk is the first token of
// the next one.
func TestMergeTrees(t *testing.T) {
	// nested builds n terms of nested with a cut after the operator that follows
	// each term in after, and one before the * that follows each term in before.
	nested := func(n int, after, before []int) string {
		var sb strings.Builder
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&sb, "n%d ", i)
			if i == n {
				break
			}
			if slices.Contains(before, i) {
				sb.WriteString("| ")
			}
			fmt.Fprintf(&sb, "×%d o%d ", i, i)
			if slices.Contains(after, i) {
				sb.WriteString("| ")
			}
		}
		return sb.String()
	}

	cases := []struct {
		name    string
		grammar *Grammar
		names   map[TokenType]string
		src     string
	}{
		{"nested, 8 terms cut after an operator (section 9)", nestedGrammar(), nestedNames, nested(8, []int{6}, nil)},
		{"nested, 8 terms cut before a *", nestedGrammar(), nestedNames, nested(8, nil, []int{6})},
		{"nested, 20 terms in three chunks", nestedGrammar(), nestedNames, nested(20, []int{6, 13}, nil)},
		{"nested, 20 terms cut before two *", nestedGrammar(), nestedNames, nested(20, nil, []int{6, 13})},
		{"nested, 20 terms cut in both ways", nestedGrammar(), nestedNames, nested(20, []int{5}, []int{12})},
		{
			"json, five pairs",
			jsonGrammar(), jsonNames,
			"{0 s1 :2 [3 n4 ,5 | n6 ]7 ,8 s9 :10 n11 ,12 s13 :14 n15 ,16 s17 :18 n19 ,20 s21 :22 [23 n24 | ,25 n26 ]27 }28",
		},
		{
			// In the second chunk the pair b folds the comma after the pair a, the first
			// terminal of an element that is still on the stack at the end of the chunk.
			"json, an object in an object, cut inside its members",
			jsonGrammar(), jsonNames,
			"{0 s1 :2 | {3 s4 :5 n6 ,7 s8 :9 n10 ,11 s12 :13 n14 | ,15 s16 :17 n18 }19 }20",
		},
		{
			"json, a long array cut inside the cycle",
			jsonGrammar(), jsonNames,
			"{0 s1 :2 [3 n4 ,5 n6 ,7 | n8 ,9 n10 ,11 n12 ,13 n14 | ,15 n16 ,17 n18 ]19 }20",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			parts := strings.Split(c.src, "|")

			// The tree of a single worker on the whole input.
			_, whole := parseChunk(t, c.grammar, c.names, 0, true, strings.Join(parts, " "), "#")
			if whole.stop != stopAccepted {
				t.Fatalf("a single worker does not accept the input: stop %d", whole.stop)
			}
			want := treeOf(whole.alpha()[0], c.names)

			parseAll := func(t *testing.T) ([]*mergeWorker, []*mergeStack) {
				var workers []*mergeWorker
				var stacks []*mergeStack
				for i, part := range parts {
					lookahead := "#"
					if i+1 < len(parts) {
						lookahead = strings.Fields(parts[i+1])[0]
					}
					w, s := parseChunk(t, c.grammar, c.names, i, i == 0, part, lookahead)
					workers, stacks = append(workers, w), append(stacks, s)
				}
				return workers, stacks
			}

			check := func(t *testing.T, s *mergeStack) {
				t.Helper()
				if s.stop != stopAccepted || !s.alphaIsNonterminal() {
					stack, state := traceOf(s, c.names)
					t.Fatalf("not accepted: %s | %s, stop %d", stack, state, s.stop)
				}
				if got := treeOf(s.alpha()[0], c.names); got != want {
					t.Errorf("got  %s\nwant %s", got, want)
				}
			}

			t.Run("left to right", func(t *testing.T) {
				workers, stacks := parseAll(t)
				for i := 1; i < len(stacks); i++ {
					if err := workers[0].combine(stacks[0], stacks[i]); err != nil {
						t.Fatal(err)
					}
				}
				check(t, stacks[0])
			})

			t.Run("right to left", func(t *testing.T) {
				workers, stacks := parseAll(t)
				for i := len(stacks) - 2; i >= 0; i-- {
					if err := workers[i].combine(stacks[i], stacks[i+1]); err != nil {
						t.Fatal(err)
					}
				}
				check(t, stacks[0])
			})
		})
	}
}

// TestMergeWindowGrows checks that the window of α and β grows when it is full,
// as the lists of the stack do, instead of stopping with a panic. The window holds
// a run for every open element, so its size depends on how deeply the input is
// nested, not on its length. Here every stack has room for four tokens, and the
// array is nested 50 times.
func TestMergeWindowGrows(t *testing.T) {
	const depth = 50
	open := "{ s : " + strings.Repeat("[ ", depth)
	closed := "n " + strings.Repeat("] ", depth) + "}"

	g := jsonGrammar()
	parse := func(id int, first bool, src string, lookahead *Token) (*mergeWorker, *mergeStack) {
		t.Helper()
		s := newMergeStack(
			NewPool(1, WithConstructor(newStackFactory[*Token](4))),
			NewPool(1, WithConstructor(newStackFactory[coppItemState](4))))
		w := &mergeWorker{g: g, id: id, ntPool: NewPool[Token](256)}
		if err := w.parse(s, chunk(jsonNames, src), first, lookahead); err != nil {
			t.Fatalf("worker %d: %v", id, err)
		}
		return w, s
	}
	end := &Token{Type: TokenTerm}

	_, whole := parse(0, true, open+closed, end)
	if whole.stop != stopAccepted || !whole.alphaIsNonterminal() {
		t.Fatalf("one worker does not accept the input: stop %d", whole.stop)
	}
	want := treeOf(whole.alpha()[0], jsonNames)

	// Cut in the middle of the opening brackets: the recombination pushes the
	// elements of the right stack, and the left window grows again.
	cut := len("{ s : ") + 2*depth/2
	right := chunk(jsonNames, open[cut:]+closed)
	w, left := parse(0, true, open[:cut], right.HeadIterator().Next())
	_, s := parse(1, false, open[cut:]+closed, end)
	if err := w.combine(left, s); err != nil {
		t.Fatal(err)
	}
	if left.stop != stopAccepted || !left.alphaIsNonterminal() {
		t.Fatalf("two workers do not accept the input: stop %d", left.stop)
	}
	if got := treeOf(left.alpha()[0], jsonNames); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestMergeAllocationsDoNotGrow checks that the worker and the recombination do
// not allocate at every pop or fold. Two workers and a recombination, with the
// pools made in the same way, must allocate as much for a sum of 2000 terms as
// for a sum of 200. The semantic action of the tests, buildTree, allocates
// nothing.
func TestMergeAllocationsDoNotGrow(t *testing.T) {
	g := nestedGrammar()

	// sum makes n terms of nested in two chunks, cut after an operator.
	sum := func(n int) []*LOS[Token] {
		var left, right strings.Builder
		for i := 1; i <= n; i++ {
			sb := &left
			if i > n/2 {
				sb = &right
			}
			sb.WriteString("n ")
			if i < n {
				sb.WriteString("× o ")
			}
		}
		return []*LOS[Token]{chunk(nestedNames, left.String()), chunk(nestedNames, right.String())}
	}

	allocs := func(chunks []*LOS[Token]) float64 {
		return testing.AllocsPerRun(5, func() {
			// The folds set Parent in the tokens: every run starts from clean ones.
			for _, c := range chunks {
				it := c.HeadIterator()
				for tok := it.Next(); tok != nil; tok = it.Next() {
					tok.Parent, tok.Child, tok.LastChild, tok.Next = nil, nil, nil, nil
				}
			}

			var workers [2]*mergeWorker
			var stacks [2]*mergeStack
			for i, c := range chunks {
				stacks[i] = newMergeStack(
					NewPool(2, WithConstructor(newStack[*Token])),
					NewPool(1, WithConstructor(newStack[coppItemState])))
				workers[i] = &mergeWorker{g: g, id: i, ntPool: NewPool[Token](8192)}

				lookahead := &Token{Type: TokenTerm}
				if i == 0 {
					lookahead = chunks[1].HeadIterator().Next()
				}
				if err := workers[i].parse(stacks[i], c, i == 0, lookahead); err != nil {
					t.Fatal(err)
				}
			}
			if err := workers[0].combine(stacks[0], stacks[1]); err != nil {
				t.Fatal(err)
			}
			if stacks[0].stop != stopAccepted {
				t.Fatalf("not accepted: stop %d", stacks[0].stop)
			}
		})
	}

	small, large := allocs(sum(200)), allocs(sum(2000))
	if large != small {
		t.Errorf("200 terms: %v allocations; 2000 terms: %v", small, large)
	}
}
