package gopapageno

// foldDoubledSuffix looks for the doubled prefix of a cyclic rule at the end of
// alpha, the window of the current state (section 11 of the specification). If it
// finds one, it calls the semantic action on the first repetition followed by the
// first symbol of the second one, and folds the suffix: alpha keeps what came
// before it, then the first token of the suffix, which now stands for the node of
// the cycle, then the rest of the second repetition. It returns alpha unchanged
// and false if no suffix of alpha is a doubled prefix.
//
// The result shares the array of alpha.
func (g *Grammar) foldDoubledSuffix(alpha []*Token, nonterminals *Pool[Token], thread int) ([]*Token, bool) {
	types := make([]TokenType, 0, g.MaxPrefixLength)

	for k := 1; k <= g.MaxPrefixLength && k <= len(alpha); k++ {
		start := len(alpha) - k

		types = types[:0]
		for _, t := range alpha[start:] {
			types = append(types, t.Type)
		}

		lhs, rule := g.findPrefixMatch(types)
		if lhs == TokenEmpty {
			continue
		}

		half := k / 2
		rhs := append([]*Token(nil), alpha[start:start+half+1]...)

		first := rhs[0]
		var flags RuleFlags
		var lhsToken *Token
		if first.Parent == nil {
			lhsToken = nonterminals.Get()
			lhsToken.Type = lhs
			flags = flags.Set(RuleCyclic)
		} else {
			lhsToken = first.Parent
			flags = flags.Set(RuleAppend)
		}

		if last := rhs[half]; last.Parent != nil {
			rhs[half] = last.Parent
			flags = flags.Set(RuleCombine)
		}

		g.Func(rule, flags, lhsToken, rhs, thread)
		first.Parent = lhsToken

		n := start + 1 + copy(alpha[start+1:], alpha[start+half+1:])
		return alpha[:n], true
	}

	return alpha, false
}
