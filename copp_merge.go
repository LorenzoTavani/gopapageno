package gopapageno

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// foldDoubledSuffix looks for the doubled prefix of a cyclic rule at the end of
// alpha, the window of the current state (section 11 of the specification). If it
// finds one, it calls the semantic action on the first repetition followed by the
// first symbol of the second one, and folds the suffix: alpha keeps what came
// before it, then the first token of the suffix, which now stands for the node of
// the cycle, then the rest of the second repetition. It returns alpha unchanged
// and false if no suffix of alpha is a doubled prefix.
//
// The result shares the array of alpha.
func (w *mergeWorker) foldDoubledSuffix(alpha []*Token) ([]*Token, bool) {
	g := w.g

	for k := 1; k <= g.MaxPrefixLength && k <= len(alpha); k++ {
		start := len(alpha) - k

		w.types = w.types[:0]
		for _, t := range alpha[start:] {
			w.types = append(w.types, t.Type)
		}

		lhs, rule := g.findPrefixMatch(w.types)
		if lhs == TokenEmpty {
			continue
		}

		half := k / 2
		w.rhs = append(w.rhs[:0], alpha[start:start+half+1]...)
		rhs := w.rhs

		first := rhs[0]
		var flags RuleFlags
		var lhsToken *Token
		if first.Parent == nil {
			lhsToken = w.ntPool.Get()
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

		g.Func(rule, flags, lhsToken, rhs, w.id)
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
	window    *stack[*Token]      // the tokens of α and β, as StateTokenStack in COPPStack; it grows when full (put)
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

// put pushes t on the window. When the window is full it grows, as the lists of
// the terminals and of the items do with a new stack: the window holds a run for
// every open element, so its size depends on how deeply the input is nested,
// which the size of the pools does not foresee. A slice of the window taken before
// put may no longer be part of it.
func (s *mergeStack) put(t *Token) {
	if s.window.Tos == len(s.window.Data) {
		s.window.Data = append(s.window.Data, nil)
		s.window.Data = s.window.Data[:cap(s.window.Data)]
		s.window.Size = len(s.window.Data)
	}
	s.window.Push(t)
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
	s.put(x)
	s.state.CurrentLen++
}

// mergeWorker parses one chunk for the new cyclic algorithm.
type mergeWorker struct {
	g      *Grammar
	id     int
	ntPool *Pool[Token]

	// Buffers reused at every pop and fold, so that these do not allocate: the
	// types of a right-hand side or of a suffix, and a copy of its tokens for the
	// semantic action. The generated actions read the tokens of rhs into variables
	// and do not keep the slice, as in the algorithm of today (rhsTokens in copp.go).
	types []TokenType
	rhs   []*Token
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

	// next moves to the next token, and tells when the chunk is over.
	var x *Token
	last := false
	next := func() {
		x = it.Next()
		last = x == nil
	}

	next()
	for {
		if last {
			return w.finish(s, lookahead)
		}

		top := s.terminals.Get()
		prec := w.g.precedence(top.Type, x.Type)

		if prec == PrecTakes && !s.items.Get().Fictitious {
			if err := w.reduce(s); err != nil {
				return err
			}
			continue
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

	s.put(x)
	s.state.CurrentLen++

	w.fold(s)
}

// fold folds the doubled suffix of α, if there is one, and shortens the window.
func (w *mergeWorker) fold(s *mergeStack) {
	if alpha, folded := w.foldDoubledSuffix(s.alpha()); folded {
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

	w.types = w.types[:0]
	for _, t := range rhs {
		w.types = append(w.types, t.Type)
	}

	lhs, rule := w.g.findRuleMatch(w.types)
	if lhs == TokenEmpty {
		return fmt.Errorf("worker %d: no rule for %v", w.id, w.types)
	}

	w.rhs = append(w.rhs[:0], rhs...)
	node := w.callRule(lhs, rule, w.rhs)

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
	s.put(node)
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

// mergePiece is an element of the stack of the next chunk, as the recombination
// reads it (section 10 of the specification, rule 1).
type mergePiece struct {
	subtree *Token // the node that enters before the element, or nil
	first   *Token // the first terminal of the run (st^L)
	last    *Token // the last terminal of the run (st^R)

	// run is the window of the run. For an element that the next worker pushed
	// with ⋖ it is the whole window, from the token that opens it; for the bottom
	// and for a fictitious element it is what follows the first terminal, because
	// a fictitious push empties the windows.
	run    []*Token
	pushed bool
}

// mergePieces reads the stack of the next chunk from the bottom to the top. The
// run of an element is in the state saved by the element above it, or in the
// current state for the top one: in the window of α, or in the window of β if α
// is a single nonterminal, which is the node between the run and the element above.
func mergePieces(right *mergeStack) (pieces []mergePiece, subtree *Token) {
	terminals := right.terminals.HeadIterator()
	items := right.items.HeadIterator()

	for last, item := terminals.Next(), items.Next(); last != nil && item != nil; last, item = terminals.Next(), items.Next() {
		pieces = append(pieces, mergePiece{first: item.First, last: last, pushed: !item.Fictitious})
	}
	pieces[0].pushed = false // the bottom

	// after reads a state: the node at the start of α, if α is a single
	// nonterminal, and the window of the run before it.
	after := func(st CyclicAutomataState) (*Token, []*Token) {
		if st.CurrentLen == 1 && !right.window.Data[st.CurrentIndex].IsTerminal() {
			return right.window.Data[st.CurrentIndex], right.window.Slice(st.PreviousIndex, st.PreviousLen)
		}
		return nil, right.window.Slice(st.CurrentIndex, st.CurrentLen)
	}

	items = right.items.HeadIterator()
	items.Next()
	for i := range pieces {
		var next CyclicAutomataState
		if i+1 < len(pieces) {
			next = items.Next().CyclicAutomataState
		} else {
			next = right.state
		}

		node, run := after(next)
		pieces[i].run = run
		if i+1 < len(pieces) {
			pieces[i+1].subtree = node
		} else {
			subtree = node
		}
	}

	return pieces, subtree
}

// combine joins the stack of the next chunk, right, onto s (section 10 of the
// specification, rules 1-7; section 11). It reads the pieces of right from the
// bottom to the top and works on s, without copying it; at the end s takes the
// lookahead of right, so that it can be combined again.
func (w *mergeWorker) combine(s, right *mergeStack) error {
	pieces, subtree := mergePieces(right)

	for _, p := range pieces {
		if p.subtree != nil {
			if err := w.enter(s, p.subtree); err != nil {
				return err
			}
		}

		// Pop while the top takes precedence over the first terminal of the run.
		top := s.terminals.Get()
		prec := w.g.precedence(top.Type, p.first.Type)
		for prec == PrecTakes && !s.items.Get().Fictitious {
			if err := w.reduce(s); err != nil {
				return err
			}
			top = s.terminals.Get()
			prec = w.g.precedence(top.Type, p.first.Type)
		}

		switch {
		case prec == PrecYields:
			s.push(p.first, false)
		case prec == PrecEquals && s.items.Length() > 1:
			w.shift(s, p.first)
		case prec == PrecEquals || prec == PrecTakes:
			// ≐ with the bottom of s, or ⋗ with a fictitious top: the element is
			// transferred, as a fictitious push.
			s.push(p.first, true)
		default:
			return fmt.Errorf("combine: no precedence between %d and %d", top.Type, p.first.Type)
		}

		if p.pushed && prec != PrecYields {
			return fmt.Errorf("combine: the next worker pushed %d, which is not pushed again", p.first.Type)
		}

		if p.last != p.first {
			s.terminals.Pop()
			s.terminals.Push(p.last)
		}

		w.jump(s, p)
	}

	if subtree != nil {
		if err := w.enter(s, subtree); err != nil {
			return err
		}
	}

	return w.finish(s, right.lookahead)
}

// enter puts a node of the next chunk into the windows, as after a pop: the state
// becomes ⟨A, α⟩. A node always comes after a terminal.
func (w *mergeWorker) enter(s *mergeStack, node *Token) error {
	if s.alphaIsNonterminal() {
		return fmt.Errorf("combine: the node %d comes right after another node", node.Type)
	}

	s.state.PreviousIndex, s.state.PreviousLen = s.state.CurrentIndex, s.state.CurrentLen
	s.state.CurrentIndex, s.state.CurrentLen = s.window.Tos, 1
	s.put(node)

	return nil
}

// jump brings the rest of the run of p into α (the jump of section 10, rule 4).
// After a pushed element α is the window of the run as the next worker left it,
// since the run started at the push in both; otherwise the rest of the run follows
// α, and every terminal of it may fold a doubled suffix.
func (w *mergeWorker) jump(s *mergeStack, p mergePiece) {
	if p.pushed {
		s.window.Tos = s.state.CurrentIndex
		for _, t := range p.run {
			s.put(t)
		}
		s.state.CurrentLen = len(p.run)
		return
	}

	for _, t := range p.run {
		s.put(t)
		s.state.CurrentLen++
		if t.IsTerminal() {
			w.fold(s)
		}
	}
}

// finish decides with the lookahead, at the end of a chunk or of a recombination
// (section 10, rule 7; section 11): it pops while the top takes precedence and is
// not fictitious, since a pop does not read the input, then records why it stops.
func (w *mergeWorker) finish(s *mergeStack, lookahead *Token) error {
	s.lookahead = lookahead

	for {
		top := s.terminals.Get()
		prec := w.g.precedence(top.Type, lookahead.Type)

		switch {
		case prec == PrecTakes && !s.items.Get().Fictitious:
			if err := w.reduce(s); err != nil {
				return err
			}
			continue
		case prec == PrecYields:
			s.stop = stopPushDeferred
		case prec == PrecEquals && top.Type == TokenTerm && lookahead.Type == TokenTerm:
			s.stop = stopAccepted
		case prec == PrecEquals:
			s.stop = stopShiftDeferred
		case prec == PrecTakes:
			s.stop = stopPopPending
		default:
			return fmt.Errorf("combine: no precedence between %d and %d", top.Type, lookahead.Type)
		}

		return nil
	}
}

// initMerge allocates the pools and the workers of the new cyclic algorithm; the
// pools of the tokens and of the nonterminals are the ones of NewCOPParser.
func (p *COPParser) initMerge(src []byte, opts *RunOptions) {
	itemPoolBaseSize := stacksCountFactored[coppItemState](src, opts)

	itemMult := 1.0
	if itemPoolBaseSize == 0 {
		itemMult = 1.0 - (0.999 * opts.ParallelFactor)
	}
	itemStackLen := stackLengthFor[coppItemState](itemMult)

	p.pools.itemStacks = make([]*Pool[stack[coppItemState]], p.concurrency)
	p.mergeWorkers = make([]*mergeWorker, p.concurrency)

	for thread := 0; thread < p.concurrency; thread++ {
		p.pools.itemStacks[thread] = NewPool(itemPoolBaseSize+1, WithConstructor(newStackFactory[coppItemState](itemStackLen)))
		p.mergeWorkers[thread] = &mergeWorker{g: p.g, id: thread, ntPool: p.pools.nonterminals[thread]}
	}
}

// parseMerge parses the chunks with the new cyclic algorithm (section 11 of the
// specification): a worker for every chunk, all at the same time, then the
// recombinations, in the order chosen by the reduction strategy. Sweep combines
// the stacks one after the other from the left; parallel combines the pairs of
// adjacent stacks at the same time, (0, 1), (2, 3) and so on, until one is left;
// mixed makes two parallel passes, then a sweep.
func (p *COPParser) parseMerge(ctx context.Context, tokensLists []*LOS[Token]) (*Token, error) {
	// A chunk without tokens has nothing to parse and no first token to give to
	// the chunk before it as lookahead.
	var chunks []int
	for i, tokens := range tokensLists {
		if tokens.Length() > 0 {
			chunks = append(chunks, i)
		}
	}
	if len(chunks) == 0 {
		chunks = []int{0}
	}

	stacks := make([]*mergeStack, len(chunks))
	workers := make([]*mergeWorker, len(chunks))
	errs := make([]error, len(chunks))

	var wg sync.WaitGroup
	for k, i := range chunks {
		lookahead := &Token{Type: TokenTerm}
		if k+1 < len(chunks) {
			lookahead = tokensLists[chunks[k+1]].HeadIterator().Next()
		}

		stacks[k] = newMergeStack(p.pools.stacks[i], p.pools.itemStacks[i])
		workers[k] = p.mergeWorkers[i]

		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[k] = workers[k].parse(stacks[k], tokensLists[i], k == 0, lookahead)
		}()
	}
	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	for passes := 0; len(stacks) > 1; passes++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		if p.reductionStrategy == ReductionSweep || (p.reductionStrategy == ReductionMixed && passes >= 2) {
			for k := 1; k < len(stacks); k++ {
				if err := workers[0].combine(stacks[0], stacks[k]); err != nil {
					return nil, err
				}
			}
			stacks = stacks[:1]
			break
		}

		pairs := len(stacks) / 2
		errs = make([]error, pairs)
		for k := 0; k < pairs; k++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[k] = workers[2*k].combine(stacks[2*k], stacks[2*k+1])
			}()
		}
		wg.Wait()

		if err := errors.Join(errs...); err != nil {
			return nil, err
		}

		// The left stack of every pair takes its place; an odd stack at the end waits
		// for the next pass.
		left := (len(stacks) + 1) / 2
		for k := 0; k < left; k++ {
			stacks[k], workers[k] = stacks[2*k], workers[2*k]
		}
		stacks, workers = stacks[:left], workers[:left]
	}

	s := stacks[0]
	if s.stop != stopAccepted || !s.alphaIsNonterminal() {
		return nil, fmt.Errorf("the input is not accepted: the parsing stops with %d", s.stop)
	}

	return s.alpha()[0], nil
}
