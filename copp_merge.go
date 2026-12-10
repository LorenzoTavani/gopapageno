package gopapageno

import "fmt"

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

// coppItemState is the state saved in an element of the stack of the new cyclic
// algorithm (section 11 of the specification).
type coppItemState struct {
	CyclicAutomataState // α and β before the push

	First      *Token // first terminal of the run (st^L); the token on the stack is the last one (st^R)
	Fictitious bool   // a fictitious push, or the bottom: the worker never pops it
}

// mergeStop says why a worker of the new cyclic algorithm stopped.
type mergeStop uint8

const (
	// stopPushDeferred: the lookahead yields precedence to the top; the push is left to the recombination.
	stopPushDeferred mergeStop = iota
	// stopShiftDeferred: the lookahead is equal in precedence to the top; the shift is left to the recombination.
	stopShiftDeferred
	// stopPopPending: the top takes precedence over the lookahead, but it is fictitious.
	stopPopPending
	// stopAccepted: # is equal in precedence to # at the bottom: the whole input is parsed.
	stopAccepted
)

// mergeStack is the stack of the new cyclic algorithm: what a worker builds and
// hands over to the recombination.
type mergeStack struct {
	terminals *LOPS[Token]        // the last terminal of every element, the bottom first
	items     *LOS[coppItemState] // the state saved by every element, in step with terminals
	window    *stack[*Token]      // the tokens of α and β, as StateTokenStack in COPPStack
	state     CyclicAutomataState // the current state: the window of α ends at the top of window

	lookahead *Token    // what comes after the chunk: the first token of the next one, or #
	stop      mergeStop // why the worker stopped
}

// newMergeStack creates an empty mergeStack.
func newMergeStack(tokenStacks *Pool[stack[*Token]], itemStacks *Pool[stack[coppItemState]]) *mergeStack {
	return &mergeStack{
		terminals: NewLOPS[Token](tokenStacks),
		items:     NewLOS[coppItemState](itemStacks),
		window:    tokenStacks.Get(),
	}
}

// alpha returns the tokens of α.
func (s *mergeStack) alpha() []*Token {
	return s.window.Slice(s.state.CurrentIndex, s.state.CurrentLen)
}

// alphaIsNonterminal tells whether α is a single nonterminal, the node of the last pop.
func (s *mergeStack) alphaIsNonterminal() bool {
	return s.state.CurrentLen == 1 && !s.window.Data[s.state.CurrentIndex].IsTerminal()
}

// push pushes x as the first terminal of a new element, which saves the current
// state. A normal element applies δpush to the windows; a fictitious one empties
// them, so the next state is ⟨ε, ε⟩.
func (s *mergeStack) push(x *Token, fictitious bool) {
	s.terminals.Push(x)
	s.items.Push(coppItemState{CyclicAutomataState: s.state, First: x, Fictitious: fictitious})

	if fictitious {
		s.state = CyclicAutomataState{CurrentIndex: s.window.Tos, PreviousIndex: s.window.Tos}
		return
	}

	if !s.alphaIsNonterminal() {
		// ⟨a, α⟩: α becomes β and a new window starts at the top.
		s.state.PreviousIndex, s.state.PreviousLen = s.state.CurrentIndex, s.state.CurrentLen
		s.state.CurrentIndex, s.state.CurrentLen = s.window.Tos, 0
	}

	// ⟨αa, β⟩ when α is a single nonterminal, otherwise the first token of the new window.
	s.window.Push(x)
	s.state.CurrentLen++
}

// mergeWorker parses one chunk for the new cyclic algorithm.
type mergeWorker struct {
	g      *Grammar
	id     int
	ntPool *Pool[Token]
}

// parse parses the tokens of a chunk into s (section 11 of the specification).
// first says whether the chunk is the first one: its bottom is #; otherwise the
// bottom is the first token of the chunk, which the recombination reads. lookahead
// is the first token of the next chunk, or # after the last chunk: the worker uses
// it only to decide, and never reads it.
func (w *mergeWorker) parse(s *mergeStack, tokens *LOS[Token], first bool, lookahead *Token) error {
	it := tokens.HeadIterator()

	bottom := &Token{Type: TokenTerm}
	if !first {
		if bottom = it.Next(); bottom == nil {
			return fmt.Errorf("worker %d: the chunk is empty", w.id)
		}
	}
	s.push(bottom, true)
	s.lookahead = lookahead

	// next moves to the next token; after the last one it gives the lookahead.
	var x *Token
	last := false
	next := func() {
		if x = it.Next(); x == nil {
			x, last = lookahead, true
		}
	}

	next()
	for {
		top := s.terminals.Get()
		prec := w.g.precedence(top.Type, x.Type)

		// The lookahead is only used to decide, but a pop does not read the input.
		if prec == PrecTakes && !s.items.Get().Fictitious {
			if err := w.reduce(s); err != nil {
				return err
			}
			continue
		}

		if last {
			switch {
			case prec == PrecYields:
				s.stop = stopPushDeferred
			case prec == PrecEquals && top.Type == TokenTerm && x.Type == TokenTerm:
				s.stop = stopAccepted
			case prec == PrecEquals:
				s.stop = stopShiftDeferred
			case prec == PrecTakes:
				s.stop = stopPopPending
			default:
				return fmt.Errorf("worker %d: no precedence between %d and %d", w.id, top.Type, x.Type)
			}
			return nil
		}

		switch {
		case prec == PrecYields:
			s.push(x, false)
		case prec == PrecEquals && s.items.Length() > 1:
			w.shift(s, x)
		case prec == PrecEquals || prec == PrecTakes:
			// ≐ with the bottom, which does not take shifts: the run starts after the
			// token that the recombination reads; or ⋗ with a fictitious top.
			s.push(x, true)
		default:
			return fmt.Errorf("worker %d: no precedence between %d and %d", w.id, top.Type, x.Type)
		}

		next()
	}
}

// shift puts x on the top element, which keeps the state it saved, applies δshift
// to the windows and folds the doubled suffix of α.
func (w *mergeWorker) shift(s *mergeStack, x *Token) {
	s.terminals.Pop()
	s.terminals.Push(x)

	if s.alphaIsNonterminal() {
		// ⟨βαa, β⟩: the window of β comes right before the one of α.
		s.state.CurrentIndex = s.state.PreviousIndex
		s.state.CurrentLen += s.state.PreviousLen
	}

	s.window.Push(x)
	s.state.CurrentLen++

	w.fold(s)
}

// fold folds the doubled suffix of α, if there is one, and shortens the window.
func (w *mergeWorker) fold(s *mergeStack) {
	if alpha, folded := w.g.foldDoubledSuffix(s.alpha(), w.ntPool, w.id); folded {
		s.state.CurrentLen = len(alpha)
		s.window.Tos = s.state.CurrentIndex + s.state.CurrentLen
	}
}

// reduce pops the top element (δpop): the right-hand side is βα if α is a single
// nonterminal, otherwise α. The state becomes ⟨A, γ⟩, where A is the new node and γ
// comes from the state saved by the element.
func (w *mergeWorker) reduce(s *mergeStack) error {
	rhs := s.alpha()
	if s.alphaIsNonterminal() {
		// The window of β comes right before the one of α.
		rhs = s.window.Slice(s.state.PreviousIndex, s.state.PreviousLen+s.state.CurrentLen)
	}

	types := make([]TokenType, len(rhs))
	for i, t := range rhs {
		types[i] = t.Type
	}

	lhs, rule := w.g.findRuleMatch(types)
	if lhs == TokenEmpty {
		return fmt.Errorf("worker %d: no rule for %v", w.id, types)
	}

	node := w.callRule(lhs, rule, append([]*Token(nil), rhs...))

	s.terminals.Pop()
	saved := *s.items.Pop()

	gammaIndex, gammaLen := saved.CurrentIndex, saved.CurrentLen
	if saved.CurrentLen == 1 && !s.window.Data[saved.CurrentIndex].IsTerminal() {
		gammaIndex, gammaLen = saved.PreviousIndex, saved.PreviousLen
	}

	s.window.Tos = gammaIndex + gammaLen
	s.state = CyclicAutomataState{
		CurrentIndex:  s.window.Tos,
		PreviousIndex: gammaIndex,
		PreviousLen:   gammaLen,
	}
	s.window.Push(node)
	s.state.CurrentLen = 1

	return nil
}

// callRule runs the semantic action of rule on rhs, a copy that it may change: when
// the last token stands for the node of a cycle, the node takes its place. The node
// of the left-hand side is the one the first token stands for, if any.
func (w *mergeWorker) callRule(lhs TokenType, rule uint16, rhs []*Token) *Token {
	var node *Token
	var flags RuleFlags

	if parent := rhs[0].Parent; parent != nil {
		node = parent
		flags = flags.Set(RuleAppend)
	} else {
		node = w.ntPool.Get()
		node.Type = lhs
		flags = flags.Set(RuleCyclic)
	}

	if last := rhs[len(rhs)-1]; last.Parent != nil {
		rhs[len(rhs)-1] = last.Parent
		flags = flags.Set(RuleCombine)
	}

	w.g.Func(rule, flags, node, rhs, w.id)

	return node
}
