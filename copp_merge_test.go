package gopapageno

import "testing"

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

		got, folded := g.foldDoubledSuffix([]*Token{o7, v8, x8, o8, v9, x9, o9}, NewPool[Token](1), 0)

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

		got, folded := g.foldDoubledSuffix([]*Token{o7, v8, x8, o8}, NewPool[Token](1), 0)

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

		got, folded := g.foldDoubledSuffix([]*Token{v1, x1, o1, v8, x8, o8}, NewPool[Token](1), 0)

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
