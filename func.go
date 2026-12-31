package xpath

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// Defined an interface of stringBuilder that compatible with
// strings.Builder(go 1.10) and bytes.Buffer(< go 1.10)
type stringBuilder interface {
	WriteByte(b byte) error
	WriteRune(r rune) (n int, err error)
	WriteString(s string) (int, error)
	Reset()
	Grow(n int)
	String() string
}

var builderPool = sync.Pool{New: func() interface{} {
	return newStringBuilder()
}}

// The XPath function list.

func predicate(q query) func(NodeNavigator) bool {
	type Predicater interface {
		Test(NodeNavigator) bool
	}
	if p, ok := q.(Predicater); ok {
		return p.Test
	}
	return func(NodeNavigator) bool { return true }
}

// positionFunc is a XPath Node Set functions position().
func positionFunc() func(query, iterator) interface{} {
	return func(q query, t iterator) interface{} {
		if p, ok := t.(positionIterator); ok {
			return float64(p.pos)
		}
		var (
			count = 1
			node  = t.Current().Copy()
		)
		test := predicate(q)
		for node.MoveToPrevious() {
			if test(node) {
				count++
			}
		}
		return float64(count)
	}
}

// lastFunc is a XPath Node Set functions last().
func lastFunc() func(query, iterator) interface{} {
	return func(q query, t iterator) interface{} {
		if p, ok := t.(positionIterator); ok {
			if n, ok := getContextSize(p.input); ok {
				return float64(n)
			}
		}
		var (
			count = 0
			node  = t.Current().Copy()
		)
		test := predicate(q)
		if node.NodeType() == AttributeNode {
			// Attributes are not siblings: MoveToFirst/MoveToNext walk the
			// parent's children, so the fallback would see one node and
			// last() on the attribute axis would always be 1. Count the
			// parent's attribute axis instead.
			if !node.MoveToParent() {
				return float64(0)
			}
			for node.MoveToNextAttribute() {
				if test(node) {
					count++
				}
			}
			return float64(count)
		}
		node.MoveToFirst()
		for {
			if test(node) {
				count++
			}
			if !node.MoveToNext() {
				break
			}
		}
		return float64(count)
	}
}

// countFunc is a XPath Node Set functions count(node-set).
func countFunc(arg query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var count = 0
		q := functionArgs(arg)
		test := predicate(q)
		switch typ := q.Evaluate(t).(type) {
		case query:
			for node := typ.Select(t); node != nil; node = typ.Select(t) {
				if test(node) {
					count++
				}
			}
		}
		return float64(count)
	}
}

// sumFunc is a XPath Node Set functions sum(node-set).
func sumFunc(arg query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var sum float64
		switch typ := functionArgs(arg).Evaluate(t).(type) {
		case query:
			for node := typ.Select(t); node != nil; node = typ.Select(t) {
				sum += stringToNumber(node.Value())
			}
		case float64:
			sum = typ
		case string:
			v, err := strconv.ParseFloat(typ, 64)
			if err != nil {
				panic(errors.New("sum() function argument type must be a node-set or number"))
			}
			sum = v
		}
		return sum
	}
}

func asNumber(t iterator, o interface{}) float64 {
	switch typ := o.(type) {
	case query:
		node := firstNodeInDocumentOrder(t, typ)
		if node == nil {
			return math.NaN()
		}
		return stringToNumber(node.Value())
	case float64:
		return typ
	case string:
		return stringToNumber(typ)
	case bool:
		if typ {
			return 1
		}
		return 0
	}
	return math.NaN()
}

// ceilingFunc is a XPath Node Set functions ceiling(node-set).
func ceilingFunc(arg query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		val := asNumber(t, functionArgs(arg).Evaluate(t))
		// if math.IsNaN(val) {
		// 	panic(errors.New("ceiling() function argument type must be a valid number"))
		// }
		return math.Ceil(val)
	}
}

// floorFunc is a XPath Node Set functions floor(node-set).
func floorFunc(arg query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		val := asNumber(t, functionArgs(arg).Evaluate(t))
		return math.Floor(val)
	}
}

// round implements XPath 1.0 round() (REC §4.4): halves round toward +Infinity
// and NaN/±Infinity pass through, so the result stays a number.
func round(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return f
	}
	if f >= -0.5 && f < 0.5 {
		return f * 0 // keep the sign of zero per §4.4
	}
	r := math.Floor(f)
	if f-r >= 0.5 {
		r++
	}
	return r
}

// roundFunc is a XPath Node Set functions round(node-set).
func roundFunc(arg query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		val := asNumber(t, functionArgs(arg).Evaluate(t))
		return round(val)
	}
}

// nameFunc is a XPath functions name([node-set]).
func nameFunc(arg query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var v NodeNavigator
		if arg == nil {
			v = t.Current()
		} else {
			v = firstNodeInDocumentOrder(t, arg.Clone())
			if v == nil {
				return ""
			}
		}
		if !hasName(v) {
			return ""
		}
		ns := v.Prefix()
		if ns == "" {
			return v.LocalName()
		}
		return ns + ":" + v.LocalName()
	}
}

// hasName reports whether the node has an expanded-name. Text and comment
// nodes have none, so name() and local-name() return an empty string for them.
func hasName(v NodeNavigator) bool {
	switch v.NodeType() {
	case TextNode, CommentNode:
		return false
	}
	return true
}

// localNameFunc is a XPath functions local-name([node-set]).
func localNameFunc(arg query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var v NodeNavigator
		if arg == nil {
			v = t.Current()
		} else {
			v = firstNodeInDocumentOrder(t, arg.Clone())
			if v == nil {
				return ""
			}
		}
		if !hasName(v) {
			return ""
		}
		return v.LocalName()
	}
}

// namespaceFunc is a XPath functions namespace-uri([node-set]).
func namespaceFunc(arg query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var v NodeNavigator
		if arg == nil {
			v = t.Current()
		} else {
			// Get the first node in the node-set if specified.
			v = firstNodeInDocumentOrder(t, arg.Clone())
			if v == nil {
				return ""
			}
		}
		// fix about namespace-uri() bug: https://github.com/antchfx/xmlquery/issues/22
		// TODO: In the next version, add NamespaceURL() to the NodeNavigator interface.
		type namespaceURL interface {
			NamespaceURL() string
		}
		if f, ok := v.(namespaceURL); ok {
			return f.NamespaceURL()
		}
		return v.Prefix()
	}
}

func asBool(t iterator, v interface{}) bool {
	switch v := v.(type) {
	case nil:
		return false
	case *NodeIterator:
		return v.MoveNext()
	case bool:
		return v
	case float64:
		return v != 0 && !math.IsNaN(v)
	case string:
		return v != ""
	case query:
		return v.Select(t) != nil
	default:
		panic(fmt.Errorf("unexpected type: %T", v))
	}
}

// stringToNumber converts a string to a number as described in XPath 1.0
// (REC 4.4): optional whitespace, an optional minus sign, a number and
// optional whitespace. Anything else, like "+1", "Infinity" or "0x10", is NaN.
// Exponents such as "1e3" are still accepted, as libxml2 does.
func stringToNumber(s string) float64 {
	s = strings.Trim(s, " \t\r\n")
	if !isNumberString(s) {
		return math.NaN()
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return math.NaN()
	}
	return f
}

// isNumberString reports whether s only contains characters allowed in an
// optionally signed decimal number, leaving the syntax checks to ParseFloat.
func isNumberString(s string) bool {
	s = strings.TrimPrefix(s, "-")
	if s == "" || s[0] != '.' && (s[0] < '0' || s[0] > '9') {
		return false
	}
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9', c == '.', c == 'e', c == 'E':
		case (c == '+' || c == '-') && (s[i-1] == 'e' || s[i-1] == 'E'):
		default:
			return false
		}
	}
	return true
}

// formatNumber converts a number to a string per the XPath 1.0 spec (REC 4.2):
// no exponent for finite values, "Infinity"/"-Infinity", "NaN", and "0" for -0.
func formatNumber(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	default:
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
}

func asString(t iterator, v interface{}) string {
	switch v := v.(type) {
	case nil:
		return ""
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return formatNumber(v)
	case string:
		return v
	case query:
		node := firstNodeInDocumentOrder(t, v)
		if node == nil {
			return ""
		}
		return node.Value()
	default:
		panic(fmt.Errorf("unexpected type: %T", v))
	}
}

// booleanFunc is a XPath functions boolean([node-set]).
func booleanFunc(arg1 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		v := functionArgs(arg1).Evaluate(t)
		return asBool(t, v)
	}
}

// numberFunc is a XPath functions number([node-set]).
func numberFunc(arg1 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		if arg1 == nil {
			return stringToNumber(t.Current().Value())
		}
		v := functionArgs(arg1).Evaluate(t)
		return asNumber(t, v)
	}
}

// stringFunc is a XPath functions string([node-set]).
func stringFunc(arg1 query) func(query, iterator) interface{} {
	return func(q query, t iterator) interface{} {
		if arg1 == nil {
			return t.Current().Value()
		}
		v := functionArgs(arg1).Evaluate(t)
		return asString(t, v)
	}
}

// startwithFunc is a XPath functions starts-with(string, string).
func startwithFunc(arg1, arg2 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		// both arguments are converted as if by string() (REC 4.2)
		m := asString(t, functionArgs(arg1).Evaluate(t))
		n := asString(t, functionArgs(arg2).Evaluate(t))
		return strings.HasPrefix(m, n)
	}
}

// endwithFunc is a XPath functions ends-with(string, string).
func endwithFunc(arg1, arg2 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		// both arguments are converted as if by string(), like
		// starts-with and contains, so numbers and booleans are accepted
		m := asString(t, functionArgs(arg1).Evaluate(t))
		n := asString(t, functionArgs(arg2).Evaluate(t))
		return strings.HasSuffix(m, n)
	}
}

// containsFunc is a XPath functions contains(string or @attr, string).
func containsFunc(arg1, arg2 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		// both arguments are converted as if by string() (REC 4.2)
		m := asString(t, functionArgs(arg1).Evaluate(t))
		n := asString(t, functionArgs(arg2).Evaluate(t))
		return strings.Contains(m, n)
	}
}

// matchesFunc is an XPath function that tests a given string against a regexp pattern.
// Note: does not support https://www.w3.org/TR/xpath-functions-31/#func-matches 3rd optional `flags` argument; if
// needed, directly put flags in the regexp pattern, such as `(?i)^pattern$` for `i` flag.
func matchesFunc(arg1, arg2 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var s string
		switch typ := functionArgs(arg1).Evaluate(t).(type) {
		case string:
			s = typ
		case query:
			node := firstNodeInDocumentOrder(t, typ)
			if node == nil {
				return false
			}
			s = node.Value()
		default:
			s = asString(t, typ)
		}
		var pattern string
		var ok bool
		if pattern, ok = functionArgs(arg2).Evaluate(t).(string); !ok {
			panic(errors.New("matches() function second argument type must be string"))
		}
		re, err := getRegexp(pattern)
		if err != nil {
			panic(fmt.Errorf("matches() function second argument is not a valid regexp pattern, err: %s", err.Error()))
		}
		return re.MatchString(s)
	}
}

// normalizespaceFunc is XPath functions normalize-space(string?)
func normalizespaceFunc(arg1 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var m string
		switch typ := functionArgs(arg1).Evaluate(t).(type) {
		case string:
			m = typ
		case query:
			node := firstNodeInDocumentOrder(t, typ)
			if node == nil {
				return ""
			}
			m = node.Value()
		default:
			m = asString(t, typ)
		}
		b := builderPool.Get().(stringBuilder)
		b.Grow(len(m))

		// Match the XML S production used by XPath normalize-space.
		m = strings.Trim(m, " \t\r\n")

		metSpace := false
		for _, c := range []byte(m) { // it's faster to iterate over []byte
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				metSpace = true
				continue
			}
			if metSpace {
				b.WriteByte(' ')
				metSpace = false
			}
			b.WriteByte(c)
		}
		result := b.String()
		b.Reset()
		builderPool.Put(b)

		return result
	}
}

// substringFunc is XPath functions substring function returns a part of a given string.
func substringFunc(arg1, arg2, arg3 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var m string
		switch typ := functionArgs(arg1).Evaluate(t).(type) {
		case string:
			m = typ
		case query:
			node := firstNodeInDocumentOrder(t, typ)
			if node == nil {
				return ""
			}
			m = node.Value()
		default:
			m = asString(t, typ)
		}

		// The position arguments are converted as if by number() (REC 4.2),
		// so a string, boolean or node-set is accepted as well.
		start := asNumber(t, functionArgs(arg2).Evaluate(t))
		// positions are in characters, not bytes (REC 4.2)
		rs := []rune(m)
		// fix https://github.com/antchfx/xpath/issues/109
		// XPath round, not math.Round: -0.5 goes to 0, so
		// substring("12345", -0.5, 3) is "12".
		start = round(start)
		if math.IsNaN(start) || start > float64(len(rs)) {
			return ""
		}
		if arg3 == nil {
			if start <= 0 {
				return m
			}
			return string(rs[int(start)-1:])
		}

		length := round(asNumber(t, functionArgs(arg3).Evaluate(t)))
		// keep positions p with start <= p < start+length, clipped to the string (REC 4.2)
		first := math.Max(start, 1)
		last := math.Min(start+length, float64(len(rs))+1)
		if !(last > first) {
			return ""
		}
		return string(rs[int(first)-1 : int(last)-1])
	}
}

// substringIndFunc is XPath functions substring-before/substring-after function returns a part of a given string.
func substringIndFunc(arg1, arg2 query, after bool) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var str string
		switch v := functionArgs(arg1).Evaluate(t).(type) {
		case string:
			str = v
		case query:
			node := firstNodeInDocumentOrder(t, v)
			if node == nil {
				return ""
			}
			str = node.Value()
		default:
			str = asString(t, v)
		}
		var word string
		switch v := functionArgs(arg2).Evaluate(t).(type) {
		case string:
			word = v
		case query:
			if node := firstNodeInDocumentOrder(t, v); node != nil {
				word = node.Value()
			}
		default:
			word = asString(t, v)
		}

		i := strings.Index(str, word)
		if i < 0 {
			return ""
		}
		if after {
			return str[i+len(word):]
		}
		return str[:i]
	}
}

// stringLengthFunc is XPATH string-length( [string] ) function that returns a number
// equal to the number of characters in a given string.
func stringLengthFunc(arg1 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		switch v := functionArgs(arg1).Evaluate(t).(type) {
		case string:
			return float64(utf8.RuneCountInString(v))
		case query:
			node := firstNodeInDocumentOrder(t, v)
			if node == nil {
				break
			}
			return float64(utf8.RuneCountInString(node.Value()))
		default:
			return float64(utf8.RuneCountInString(asString(t, v)))
		}
		return float64(0)
	}
}

// translateFunc is XPath functions translate() function returns a replaced string.
func translateFunc(arg1, arg2, arg3 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		str := asString(t, functionArgs(arg1).Evaluate(t))
		src := asString(t, functionArgs(arg2).Evaluate(t))
		dst := asString(t, functionArgs(arg3).Evaluate(t))

		// Pair by character position. The first occurrence of each source
		// character wins, and a missing destination means deletion.
		dstRunes := []rune(dst)
		replace := make(map[rune]rune)
		for i, s := range []rune(src) {
			if _, seen := replace[s]; seen {
				continue
			}
			d := rune(-1)
			if i < len(dstRunes) {
				d = dstRunes[i]
			}
			replace[s] = d
		}
		return strings.Map(func(r rune) rune {
			if d, ok := replace[r]; ok {
				return d
			}
			return r
		}, str)
	}
}

// translateFuncConst is the translate() fast path when src and dst are literal strings.
func translateFuncConst(arg1 query, src, dst string) func(query, iterator) interface{} {
	srcRunes := []rune(src)
	dstRunes := []rune(dst)
	replace := make([]string, 0, 2*len(srcRunes))
	for i, s := range srcRunes {
		d := ""
		if i < len(dstRunes) {
			d = string(dstRunes[i])
		}
		replace = append(replace, string(s), d)
	}
	replacer := strings.NewReplacer(replace...)
	return func(_ query, t iterator) interface{} {
		return replacer.Replace(asString(t, functionArgs(arg1).Evaluate(t)))
	}
}

// regexpReplacement converts XPath escapes and group references in one pass.
// Go's regexp package uses $$ for a literal dollar and needs braces to
// separate a group from any text that follows it.
func regexpReplacement(s string, groups int) string {
	if !strings.ContainsAny(s, `\$`) {
		return s
	}
	b := newStringBuilder()
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == '$') {
			i++
			if s[i] == '$' {
				b.WriteByte('$')
			}
			b.WriteByte(s[i])
			continue
		}
		if s[i] != '$' || i+1 == len(s) || s[i+1] < '0' || s[i+1] > '9' {
			b.WriteByte(s[i])
			continue
		}
		// A single digit always belongs to the reference, even for a
		// missing group. Read more digits as long as the group exists.
		// With two groups, $23 means group 2 followed by a literal 3.
		i++
		n := int(s[i] - '0')
		for i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
			next := n*10 + int(s[i+1]-'0')
			if next > 9 && next > groups {
				break
			}
			n = next
			i++
		}
		if n <= groups {
			b.WriteString("${")
			b.WriteString(strconv.Itoa(n))
			b.WriteByte('}')
		}
	}
	return b.String()
}

// replaceFunc is XPath functions replace() function returns a replaced string.
func replaceFunc(arg1, arg2, arg3 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		str := asString(t, functionArgs(arg1).Evaluate(t))
		src := asString(t, functionArgs(arg2).Evaluate(t))
		dst := asString(t, functionArgs(arg3).Evaluate(t))
		e, err := getRegexp(src)
		if err != nil {
			panic(fmt.Errorf("replace() function second argument is not a valid regexp pattern, err: %s", err.Error()))
		}

		return e.ReplaceAllString(str, regexpReplacement(dst, e.NumSubexp()))
	}
}

// notFunc is XPATH functions not(expression) function operation.
func notFunc(arg1 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		return !asBool(t, functionArgs(arg1).Evaluate(t))
	}
}

// langFunc is XPath functions lang(string). It reports whether the
// xml:lang of the context node, or of its nearest ancestor that has one,
// is the given language or a sublanguage of it, ignoring case (REC 4.3).
func langFunc(arg1 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		// Copy the context node first: a predicate in the argument
		// moves t.Current() while it is evaluated.
		node := t.Current().Copy()
		lang := asString(t, functionArgs(arg1).Evaluate(t))
		for {
			if node.NodeType() == ElementNode {
				if v, ok := xmlLang(node.Copy()); ok {
					if len(v) > len(lang) && v[len(lang)] == '-' {
						v = v[:len(lang)]
					}
					return strings.EqualFold(v, lang)
				}
			}
			if !node.MoveToParent() {
				return false
			}
		}
	}
}

// xmlLang returns the value of the xml:lang attribute of the element n.
func xmlLang(n NodeNavigator) (string, bool) {
	for n.MoveToNextAttribute() {
		if n.LocalName() == "lang" && n.Prefix() == "xml" {
			return n.Value(), true
		}
	}
	return "", false
}

// concatFunc is the concat function concatenates two or more
// strings and returns the resulting string.
// concat( string1 , string2 [, stringn]* )
func concatFunc(args ...query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		b := builderPool.Get().(stringBuilder)
		for _, v := range args {
			v = functionArgs(v)
			b.WriteString(asString(t, v.Evaluate(t)))
		}
		result := b.String()
		b.Reset()
		builderPool.Put(b)

		return result
	}
}

// https://github.com/antchfx/xpath/issues/43
func functionArgs(q query) query {
	if _, ok := q.(*functionQuery); ok {
		return q
	}
	return q.Clone()
}

func reverseFunc(q query, t iterator) func() NodeNavigator {
	var list []NodeNavigator
	for {
		node := q.Select(t)
		if node == nil {
			break
		}
		list = append(list, node.Copy())
	}
	i := len(list)
	return func() NodeNavigator {
		if i <= 0 {
			return nil
		}
		i--
		node := list[i]
		return node
	}
}

// string-join is a XPath Node Set functions string-join(node-set, separator).
func stringJoinFunc(input, arg1 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		var separator string
		switch v := functionArgs(arg1).Evaluate(t).(type) {
		case string:
			separator = v
		case query:
			node := firstNodeInDocumentOrder(t, v)
			if node != nil {
				separator = node.Value()
			}
		}

		q := functionArgs(input)
		test := predicate(q)
		var parts []string
		switch v := q.Evaluate(t).(type) {
		case string:
			return v
		case query:
			for node := v.Select(t); node != nil; node = v.Select(t) {
				if test(node) {
					parts = append(parts, node.Value())
				}
			}
		}
		return strings.Join(parts, separator)
	}
}

// lower-case is XPATH function that converts a string to lower case.
func lowerCaseFunc(arg1 query) func(query, iterator) interface{} {
	return func(_ query, t iterator) interface{} {
		v := functionArgs(arg1).Evaluate(t)
		return strings.ToLower(asString(t, v))
	}
}
