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
