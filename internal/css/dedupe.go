package css

import (
	"hash/fnv"
	"sort"
	"strings"
)

// statementsHash returns a hash of a rule's declaration body, order-independent,
// used to detect rules with identical declarations. Statements are sorted by
// property first so that declaration order does not affect the hash.
func statementsHash(rule *Rule) uint64 {
	// A comment (which has no property) sorts to the front and doesn't count.
	sort.SliceStable(rule.Statements, func(i, j int) bool {
		return rule.Statements[i].Property < rule.Statements[j].Property
	})

	h := fnv.New64a()
	for _, st := range rule.Statements {
		if st.Comment != nil {
			continue
		}
		_, _ = h.Write([]byte(st.Raw))
		_, _ = h.Write([]byte(st.Property))
		_, _ = h.Write([]byte(st.Value))
	}
	return h.Sum64()
}

// MergeDuplicates folds top-level rules that share an identical declaration body
// into a single rule with a comma-separated selector group. This is the optional
// compression pass inherited from scarlet; standard Stylus output leaves it off.
// At-rule blocks and other non-rule nodes pass through untouched (their nested
// rules are not merged). So do at-rules that only hold declarations, which are
// Rules here: `@page :left, @page :right` is not a selector group.
//
//	a { color: blue }
//	p { color: blue }  =>  a, p { color: blue }
func MergeDuplicates(nodes []Node) []Node {
	result := make([]Node, 0, len(nodes))
	seen := map[uint64]*Rule{}

	for _, n := range nodes {
		rule, ok := n.(*Rule)
		if !ok || strings.HasPrefix(rule.Selector, "@") {
			result = append(result, n)
			continue
		}
		h := statementsHash(rule)
		if existing, ok := seen[h]; ok {
			existing.Duplicates = append(existing.Duplicates, rule)
		} else {
			result = append(result, rule)
			seen[h] = rule
		}
	}

	return result
}
