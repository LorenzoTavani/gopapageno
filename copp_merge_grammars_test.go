package gopapageno

import (
	"strconv"
	"strings"
	"testing"
)

// The grammars of examples/nested/copp and examples/json/copp, for the tests of the
// new cyclic algorithm. The tables are copied from the generated parsers; the
// semantic action only builds the tree, with buildTree.

// Symbols of examples/nested/copp.
const (
	nestedE = TokenEmpty + 1 + iota
	nestedS
	nestedV
)

const (
	nestedNUMBER = TokenTerm + 1 + iota
	nestedOPERATOR
	nestedTIMES
)

// nestedNames are the names of the symbols of nested in the hand traces.
var nestedNames = map[TokenType]string{
	TokenTerm: "#", nestedNUMBER: "n", nestedOPERATOR: "o", nestedTIMES: "×",
	nestedE: "E", nestedS: "S", nestedV: "V",
}

func nestedGrammar() *Grammar {
	return &Grammar{
		NumTerminals:              4,
		NumNonterminals:           4,
		MaxRHSLength:              4,
		CompressedRules:           rulesOfNested,
		MaxPrefixLength:           6,
		CompressedPrefixes:        prefixesOfNested,
		BitPackedPrecedenceMatrix: []uint64{33981012},
		Func:                      buildTree,
		ParsingStrategy:           COPP,
	}
}

// Symbols of examples/json/copp.
const (
	jsonArrayElementsValue = TokenEmpty + 1 + iota
	jsonDocument
	jsonElements
	jsonElementsObjectValue
	jsonElementsValue
	jsonMembers
	jsonMembersPair
)

const (
	jsonBOOL = TokenTerm + 1 + iota
	jsonCOLON
	jsonCOMMA
	jsonLCURLY
	jsonLSQUARE
	jsonNULL
	jsonNUMBER
	jsonRCURLY
	jsonRSQUARE
	jsonSTRING
)

// jsonNames are the names of the symbols of json in the hand traces (section 10 of
// the specification): the three nonterminals of the values are all V.
var jsonNames = map[TokenType]string{
	TokenTerm: "#", jsonLCURLY: "{", jsonRCURLY: "}", jsonLSQUARE: "[", jsonRSQUARE: "]",
	jsonCOMMA: ",", jsonCOLON: ":", jsonSTRING: "s", jsonNUMBER: "n", jsonBOOL: "n", jsonNULL: "n",
	jsonArrayElementsValue: "V", jsonElementsObjectValue: "V", jsonElementsValue: "V",
	jsonMembersPair: "P", jsonElements: "L", jsonMembers: "M", jsonDocument: "D",
}

func jsonGrammar() *Grammar {
	return &Grammar{
		NumTerminals:              11,
		NumNonterminals:           8,
		MaxRHSLength:              3,
		CompressedRules:           []uint16{0, 0, 10, 1, 23, 4, 46, 5, 69, 7, 92, 32769, 105, 32772, 108, 32773, 136, 32774, 184, 32775, 187, 32778, 190, 0, 0, 1, 32771, 28, 0, 0, 3, 1, 37, 4, 40, 5, 43, 3, 0, 0, 3, 1, 0, 3, 2, 0, 0, 0, 1, 32771, 51, 0, 0, 3, 1, 60, 4, 63, 5, 66, 3, 3, 0, 3, 4, 0, 3, 5, 0, 0, 0, 1, 32771, 74, 0, 0, 3, 1, 83, 4, 86, 5, 89, 3, 6, 0, 3, 7, 0, 3, 8, 0, 0, 0, 1, 32771, 97, 0, 0, 1, 7, 102, 6, 9, 0, 5, 10, 0, 0, 0, 3, 6, 117, 7, 125, 32776, 133, 0, 0, 1, 32776, 122, 4, 11, 0, 0, 0, 1, 32776, 130, 4, 12, 0, 4, 13, 0, 0, 0, 5, 1, 149, 3, 157, 4, 165, 5, 173, 32777, 181, 0, 0, 1, 32777, 154, 1, 14, 0, 0, 0, 1, 32777, 162, 1, 15, 0, 0, 0, 1, 32777, 170, 1, 16, 0, 0, 0, 1, 32777, 178, 1, 17, 0, 1, 18, 0, 5, 19, 0, 5, 20, 0, 5, 21, 1, 32770, 195, 0, 0, 3, 1, 204, 4, 207, 5, 210, 7, 22, 0, 7, 23, 0, 7, 24, 0},
		MaxPrefixLength:           4,
		CompressedPrefixes:        []uint16{0, 0, 8, 4, 19, 5, 57, 1, 95, 1, 113, 1, 211, 4, 229, 5, 307, 7, 385, 0, 0, 1, 32771, 24, 0, 0, 3, 4, 33, 5, 41, 1, 49, 0, 0, 1, 32771, 38, 3, 0, 0, 0, 0, 1, 32771, 46, 3, 0, 0, 0, 0, 1, 32771, 54, 3, 0, 0, 0, 0, 1, 32771, 62, 0, 0, 3, 4, 71, 5, 79, 1, 87, 0, 0, 1, 32771, 76, 3, 0, 0, 0, 0, 1, 32771, 84, 3, 0, 0, 0, 0, 1, 32771, 92, 3, 0, 0, 0, 0, 1, 32771, 100, 0, 0, 1, 4, 105, 0, 0, 1, 32771, 110, 3, 0, 0, 0, 0, 1, 32771, 118, 0, 0, 9, 5, 139, 4, 147, 1, 155, 5, 163, 1, 171, 4, 179, 5, 187, 1, 195, 1, 203, 0, 0, 1, 32771, 144, 3, 1, 0, 0, 0, 1, 32771, 152, 3, 4, 0, 0, 0, 1, 32771, 160, 3, 1, 0, 0, 0, 1, 32771, 168, 3, 4, 0, 0, 0, 1, 32771, 176, 3, 8, 0, 0, 0, 1, 32771, 184, 3, 8, 0, 0, 0, 1, 32771, 192, 3, 8, 0, 0, 0, 1, 32771, 200, 3, 3, 0, 0, 0, 1, 32771, 208, 3, 4, 0, 0, 0, 1, 32771, 216, 0, 0, 1, 1, 221, 0, 0, 1, 32771, 226, 3, 0, 0, 0, 0, 1, 32771, 234, 0, 0, 7, 4, 251, 5, 259, 1, 267, 1, 275, 1, 283, 4, 291, 5, 299, 0, 0, 1, 32771, 256, 3, 3, 0, 0, 0, 1, 32771, 264, 3, 3, 0, 0, 0, 1, 32771, 272, 3, 1, 0, 0, 0, 1, 32771, 280, 3, 8, 0, 0, 0, 1, 32771, 288, 3, 3, 0, 0, 0, 1, 32771, 296, 3, 8, 0, 0, 0, 1, 32771, 304, 3, 8, 0, 0, 0, 1, 32771, 312, 0, 0, 7, 4, 329, 5, 337, 1, 345, 1, 353, 1, 361, 4, 369, 5, 377, 0, 0, 1, 32771, 334, 3, 3, 0, 0, 0, 1, 32771, 342, 3, 3, 0, 0, 0, 1, 32771, 350, 3, 1, 0, 0, 0, 1, 32771, 358, 3, 8, 0, 0, 0, 1, 32771, 366, 3, 3, 0, 0, 0, 1, 32771, 374, 3, 8, 0, 0, 0, 1, 32771, 382, 3, 8, 0, 0, 0, 1, 32771, 390, 0, 0, 1, 7, 395, 0, 0, 1, 32771, 400, 6, 9, 0},
		BitPackedPrecedenceMatrix: []uint64{2691009079795864916, 1536167278698648601, 36635736172136484, 1301856705847434},
		Func:                      buildTree,
		ParsingStrategy:           COPP,
	}
}

// buildTree is a semantic action that only builds the tree, as the generated actions do.
func buildTree(rule uint16, flags RuleFlags, lhs *Token, rhs []*Token, thread int) {
	last := len(rhs) - 1

	if flags.Has(RuleAppend) {
		lhs.LastChild.Next = rhs[1]
	} else {
		lhs.Child = rhs[0]
		if last > 0 {
			rhs[0].Next = rhs[1]
		}
	}

	for i := 1; i < last; i++ {
		rhs[i].Next = rhs[i+1]
	}

	if flags.Has(RuleCombine) {
		rhs[last-1].Next = rhs[last].Child
		lhs.LastChild = rhs[last].LastChild
	} else {
		lhs.LastChild = rhs[last]
	}
}

// chunk builds the list of tokens of a chunk from the names of their symbols,
// separated by spaces; a name may end with the subscript to show in the traces,
// for example "n4" or "×7".
func chunk(names map[TokenType]string, src string) *LOS[Token] {
	// Several terminals of json share a name (n is NUMBER, BOOL and NULL): the
	// smallest type is taken, so that the chunk is always the same.
	types := make(map[string]TokenType, len(names))
	for t, name := range names {
		if old, ok := types[name]; t.IsTerminal() && (!ok || t < old) {
			types[name] = t
		}
	}

	tokens := NewLOS[Token](NewPool(1, WithConstructor(newStack[Token])))
	for _, field := range strings.Fields(src) {
		name := strings.TrimRight(field, "0123456789")
		t := Token{Type: types[name]}
		if sub := field[len(name):]; sub != "" {
			t.Value, _ = strconv.Atoi(sub)
		}
		tokens.Push(t)
	}

	return tokens
}

// symbol writes the name of a token, with its Value as subscript when it is an int.
func symbol(sb *strings.Builder, names map[TokenType]string, t *Token) {
	sb.WriteString(names[t.Type])
	if v, ok := t.Value.(int); ok {
		for _, digit := range strconv.Itoa(v) {
			sb.WriteRune('₀' + digit - '0')
		}
	}
}

// stateTrace writes ⟨α, β⟩ with the names of the symbols, ε for an empty window.
func stateTrace(sb *strings.Builder, names map[TokenType]string, window *stack[*Token], st CyclicAutomataState) {
	part := func(index, length int) {
		if length == 0 {
			sb.WriteString("ε")
		}
		for _, t := range window.Slice(index, length) {
			sb.WriteString(names[t.Type])
		}
	}

	sb.WriteString("⟨")
	part(st.CurrentIndex, st.CurrentLen)
	sb.WriteString(", ")
	part(st.PreviousIndex, st.PreviousLen)
	sb.WriteString("⟩")
}

// traceOf writes the stack and the state of s in the notation of the hand traces of
// the specification: the bottom, then every element as [first…last,⟨α, β⟩], with ᶠ
// after a fictitious one.
func traceOf(s *mergeStack, names map[TokenType]string) (stack, state string) {
	var sb strings.Builder

	terminals := s.terminals.HeadIterator()
	items := s.items.HeadIterator()
	for i := 0; ; i++ {
		last, item := terminals.Next(), items.Next()
		if last == nil || item == nil {
			break
		}

		if i == 0 {
			symbol(&sb, names, last)
			continue
		}

		sb.WriteString(" [")
		symbol(&sb, names, item.First)
		if last != item.First {
			sb.WriteString("…")
			symbol(&sb, names, last)
		}
		sb.WriteString(",")
		stateTrace(&sb, names, s.window, item.CyclicAutomataState)
		sb.WriteString("]")
		if item.Fictitious {
			sb.WriteString("ᶠ")
		}
	}
	stack = sb.String()

	sb.Reset()
	stateTrace(&sb, names, s.window, s.state)

	return stack, sb.String()
}

// treeOf writes the tree rooted at root as in the specification: a nonterminal is
// followed by its children in parentheses, a terminal by its subscript.
func treeOf(root *Token, names map[TokenType]string) string {
	var sb strings.Builder

	var walk func(t *Token)
	walk = func(t *Token) {
		symbol(&sb, names, t)
		if t.Child == nil {
			return
		}

		sb.WriteString("(")
		for c := t.Child; c != nil; c = c.Next {
			walk(c)
			if c == t.LastChild {
				break
			}
			sb.WriteString(" ")
		}
		sb.WriteString(")")
	}

	walk(root)

	return sb.String()
}

// parseChunk parses a chunk with a worker of its own, as in TestMergeWorker.
func parseChunk(t *testing.T, g *Grammar, names map[TokenType]string, id int, first bool, src, lookahead string) (*mergeWorker, *mergeStack) {
	t.Helper()

	tokenStacks := NewPool(2, WithConstructor(newStack[*Token]))
	itemStacks := NewPool(1, WithConstructor(newStack[coppItemState]))
	s := newMergeStack(tokenStacks, itemStacks)

	w := &mergeWorker{g: g, id: id, ntPool: NewPool[Token](256)}
	if err := w.parse(s, chunk(names, src), first, chunk(names, lookahead).Get()); err != nil {
		t.Fatalf("worker %d: %v", id, err)
	}

	return w, s
}

// pieceOf writes a piece of the stack of the next chunk: the node that enters
// before it, the first and the last terminal, then its run, after "run" for an
// element pushed with ⋖ (the whole window) or after "rest" otherwise.
func pieceOf(p mergePiece, names map[TokenType]string) string {
	var sb strings.Builder

	if p.subtree != nil {
		symbol(&sb, names, p.subtree)
		sb.WriteString(" then ")
	}

	symbol(&sb, names, p.first)
	if p.last != p.first {
		sb.WriteString("…")
		symbol(&sb, names, p.last)
	}

	if p.pushed {
		sb.WriteString(" run")
	} else {
		sb.WriteString(" rest")
	}

	if len(p.run) == 0 {
		sb.WriteString(" ε")
	}
	for _, t := range p.run {
		sb.WriteString(" ")
		symbol(&sb, names, t)
	}

	return sb.String()
}
