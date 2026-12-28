package xpath

import (
	"testing"
)

func TestPositionalCondition(t *testing.T) {
	tests := []struct {
		name string
		node node
		want bool
	}{
		{"numeric literal", newOperandNode(float64(1)), true},
		{"string literal", newOperandNode("text"), false},
		{"position()", newFunctionNode("position", "", nil), true},
		{"last()", newFunctionNode("last", "", nil), true},
		{"count()", newFunctionNode("count", "", nil), true},
		{"sum()", newFunctionNode("sum", "", nil), true},
		{"string-length()", newFunctionNode("string-length", "", nil), true},
		{"number()", newFunctionNode("number", "", nil), true},
		{"floor()", newFunctionNode("floor", "", nil), true},
		{"ceiling()", newFunctionNode("ceiling", "", nil), true},
		{"round()", newFunctionNode("round", "", nil), true},
		{"name()", newFunctionNode("name", "", nil), false},
		{"normalize-space()", newFunctionNode("normalize-space", "", nil), false},
		{"string(count())", newFunctionNode("string", "", []node{newFunctionNode("count", "", nil)}), true},
		{"+", newOperatorNode("+", newOperandNode("a"), newOperandNode("b")), true},
		{"-", newOperatorNode("-", newOperandNode("a"), newOperandNode("b")), true},
		{"*", newOperatorNode("*", newOperandNode("a"), newOperandNode("b")), true},
		{"div", newOperatorNode("div", newOperandNode("a"), newOperandNode("b")), true},
		{"mod", newOperatorNode("mod", newOperandNode("a"), newOperandNode("b")), true},
		{"@href", newAxisNode("attribute", AttributeNode, "href", "", "", nil), false},
		{"= non-positional", newOperatorNode("=", newOperandNode("a"), newOperandNode("b")), false},
		{"!= non-positional", newOperatorNode("!=", newOperandNode("a"), newOperandNode("b")), false},
		{"position()=1", newOperatorNode("=", newFunctionNode("position", "", nil), newOperandNode(float64(1))), true},
		{"count()=1", newOperatorNode("=", newFunctionNode("count", "", nil), newOperandNode(float64(1))), false},
		{"1 or 2", newOperatorNode("or", newOperandNode(float64(1)), newOperandNode(float64(2))), false},
		{"count()=last()", newOperatorNode("=", newFunctionNode("count", "", nil), newFunctionNode("last", "", nil)), true},
		{"string-length(position())=1", newOperatorNode("=", newFunctionNode("string-length", "", []node{newFunctionNode("position", "", nil)}), newOperandNode(float64(1))), true},
		{"last()-1", newOperatorNode("-", newFunctionNode("last", "", nil), newOperandNode(float64(1))), true},
		{"(last())", newGroupNode(newFunctionNode("last", "", nil)), true},
		{"(position()=1)", newGroupNode(newOperatorNode("=", newFunctionNode("position", "", nil), newOperandNode(float64(1)))), true},
		{"(number('1'))", newGroupNode(newFunctionNode("number", "", []node{newOperandNode("1")})), true},
		{"(name())", newGroupNode(newFunctionNode("name", "", nil)), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := positionalCondition(tt.node); got != tt.want {
				t.Errorf("positionalCondition(%s) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestLogicals(t *testing.T) {
	test_xpath_elements(t, book_example, `//book[1 + 1]`, 9)
	test_xpath_elements(t, book_example, `//book[1 * 2]`, 9)
	test_xpath_elements(t, book_example, `//book[4 div 2]`, 9)
	test_xpath_count(t, book_example, `//book[5 div 2]`, 0) // 2.5 is not a position
	test_xpath_count(t, book_example, `//book[3 div 2]`, 0)
	test_xpath_elements(t, book_example, `//book[3 - 2]`, 3)
	test_xpath_elements(t, book_example, `//book[price > 35]`, 15, 25)
	test_xpath_elements(t, book_example, `//book[price >= 30]`, 3, 15, 25)
	test_xpath_elements(t, book_example, `//book[price < 30]`, 9)
	test_xpath_elements(t, book_example, `//book[price <= 30]`, 3, 9)
	test_xpath_elements(t, book_example, `//book[count(author) > 1]`, 15)
	test_xpath_elements(t, book_example, `//book[position() mod 2 = 0]`, 9, 25)
}

func TestNumberComparisonDocumentOrder(t *testing.T) {
	// Comparing numbers in a predicate does not make it positional, so
	// "//" still returns the nodes in document order.
	/*
		<r>
			<a><b/></a>
			<b><b/></b>
		</r>
	*/
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "a", createElement(3, "b")),
		createElement(5, "b", createElement(6, "b"))))
	test_xpath_elements(t, doc, `//b`, 3, 5, 6)
	test_xpath_elements(t, doc, `//b[1 = 1]`, 3, 5, 6)
	test_xpath_elements(t, doc, `//b[count(a) = 0]`, 3, 5, 6)
	test_xpath_elements(t, doc, `//b[not(count(b) > 1)]`, 3, 5, 6)
	test_xpath_elements(t, doc, `(//b[string-length(name()) = 1])[1]`, 3)
	// position() and last() still count the nodes of each parent.
	test_xpath_elements(t, doc, `//b[position() = 1]`, 3, 5, 6)
	test_xpath_elements(t, doc, `//b[count(b) + 1 = last()]`, 3, 6)
}

func TestDescendantPredicateBeforeDescendantStep(t *testing.T) {
	// The outer a does not match the predicate, but the inner one does.
	/*
		<r>
			<a>
				<a k="1"><b/></a>
			</a>
		</r>
	*/
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "a",
			createElementAttr(3, "a", map[string]string{"k": "1"}, createElement(4, "b")))))
	test_xpath_elements(t, doc, `//descendant::a[@k = 1]//b`, 4)
	test_xpath_elements(t, doc, `//descendant::a[@k]//b`, 4)
	test_xpath_elements(t, doc, `/r/descendant::a[@k = 1]/descendant::b`, 4)
	test_xpath_elements(t, doc, `/r/descendant::a[position() = 2]/descendant::b[1 = 1]`, 4)
}

func TestPositions(t *testing.T) {
	test_xpath_elements(t, employee_example, `/empinfo/employee[2]`, 8)
	test_xpath_elements(t, employee_example, `//employee[position() = 2]`, 8)
	test_xpath_elements(t, employee_example, `/empinfo/employee[2]/name`, 9)
	test_xpath_elements(t, employee_example, `//employee[position() > 1]`, 8, 13)
	test_xpath_elements(t, employee_example, `//employee[position() <= 2]`, 3, 8)
	test_xpath_elements(t, employee_example, `//employee[last()]`, 13)
	test_xpath_elements(t, employee_example, `//employee[position() = last()]`, 13)
	test_xpath_elements(t, book_example, `//book[@category = "web"][2]`, 25)
	test_xpath_elements(t, book_example, `//book[@category = "web"][last()]`, 25)
	test_xpath_elements(t, book_example, `(//book[@category = "web"])[2]`, 25)
	test_xpath_elements(t, book_example, `(//book[@category = "web"])[last()]`, 25)
	test_xpath_elements(t, employee_example, `(//employee)[last()]`, 13)
	test_xpath_elements(t, book_example, `(//author)[last()]`, 27)
}

func TestFractionalPositions(t *testing.T) {
	// A number predicate is true only when it equals the context position,
	// so a number that is not an integer selects nothing.
	test_xpath_count(t, employee_example, `//employee[1.5]`, 0)
	test_xpath_count(t, employee_example, `//employee[0.5]`, 0)
	test_xpath_count(t, employee_example, `/empinfo/employee[2.5]`, 0)
	test_xpath_count(t, employee_example, `(//employee)[1.5]`, 0)
	test_xpath_count(t, employee_example, `//employee[@id][1.5]`, 0)
	test_xpath_count(t, employee_example, `//employee[last() div 2]`, 0)
	test_xpath_count(t, employee_example, `//employee[number("a")]`, 0)
	test_xpath_elements(t, employee_example, `//employee[2.0]`, 8)
	test_xpath_elements(t, book_example, `//book[last() div 2]`, 9)
}

func TestPredicates(t *testing.T) {
	test_xpath_elements(t, employee_example, `//employee[name]`, 3, 8, 13)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id]`, 3, 8, 13)
	test_xpath_elements(t, book_example, `//book[@category = "web"]`, 15, 25)
	test_xpath_elements(t, book_example, `//book[author = "J K. Rowling"]`, 9)
	test_xpath_elements(t, book_example, `//book[./author/text() = "J K. Rowling"]`, 9)
	test_xpath_elements(t, book_example, `//book[year = 2005]`, 3, 9)
	test_xpath_elements(t, book_example, `//year[text() = 2005]`, 6, 12)
	test_xpath_elements(t, employee_example, `/empinfo/employee[1][@id=1]`, 3)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id][2]`, 8)
}

func TestOperators(t *testing.T) {
	test_xpath_elements(t, employee_example, `//designation[@discipline and @experience]`, 5, 10)
	test_xpath_elements(t, employee_example, `//designation[@discipline or @experience]`, 5, 10, 15)
	test_xpath_elements(t, employee_example, `//designation[@discipline | @experience]`, 5, 10, 15)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id != "2" ]`, 3, 13)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id and @id = "2"]`, 8)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id = "1" or @id = "2"]`, 3, 8)
}

func TestNestedPredicates(t *testing.T) {
	test_xpath_elements(t, employee_example, `//employee[./name[@from]]`, 8)
	test_xpath_elements(t, employee_example, `//employee[.//name[@from = "CA"]]`, 8)
}

func TestNestedPredicateKeepsContextNode(t *testing.T) {
	// In p[a[@x] = @id], @id is evaluated against p after a[@x] has
	// evaluated its own predicate on each a.
	/*
		<r>
			<p id="1"><a x="1">1</a><a>2</a></p>
			<p id="2"><a>1</a><a x="2">2</a></p>
			<p id="3"><a x="3">a</a></p>
		</r>
	*/
	a := func(line int, x, text string) *TNode {
		n := createElement(line, "a", createNode(text, TextNode))
		if x != "" {
			n.addAttribute("x", x)
		}
		return n
	}
	doc := createElement(0, "",
		createElement(1, "r",
			createElementAttr(2, "p", map[string]string{"id": "1"}, a(3, "1", "1"), a(4, "", "2")),
			createElementAttr(5, "p", map[string]string{"id": "2"}, a(6, "", "1"), a(7, "2", "2")),
			createElementAttr(8, "p", map[string]string{"id": "3"}, a(9, "3", "a")),
		),
	)
	test_xpath_elements(t, doc, `//p[a[@x] = @id]`, 2, 5)
	test_xpath_elements(t, doc, `//p[@id = a[@x]]`, 2, 5)
	test_xpath_elements(t, doc, `//p[a[@x] != @id]`, 8)
	test_xpath_elements(t, doc, `//p[a[@x]/@x = @id]`, 2, 5, 8)
	test_xpath_elements(t, doc, `//p[string(a[@x]) = @id]`, 2, 5)
	test_xpath_elements(t, doc, `//p[number(a[@x]) = @id]`, 2, 5)
	test_xpath_elements(t, doc, `//p[contains(a[@x], @id)]`, 2, 5)
	test_xpath_elements(t, doc, `//p[concat(a[@x], '-', @id) = '1-1']`, 2)
	test_xpath_eval(t, doc, `count(//p[a[@x] = @id])`, float64(2))
}

func TestPositionalStepKeepsContextNode(t *testing.T) {
	// In p[q/a[1] = @id], the step a[1] is selected for each q, and @id is
	// still evaluated against p afterwards.
	/*
		<r>
			<p id="1"><q><a>1</a></q></p>
			<p id="2"><q><a>1</a></q></p>
		</r>
	*/
	p := func(line int, id string) *TNode {
		return createElementAttr(line, "p", map[string]string{"id": id},
			createElement(line+1, "q", createElement(line+2, "a", createNode("1", TextNode))))
	}
	doc := createElement(0, "", createElement(1, "r", p(2, "1"), p(5, "2")))
	test_xpath_elements(t, doc, `//p[q/a[1] = @id]`, 2)
	test_xpath_elements(t, doc, `//p[q/a[last()] = @id]`, 2)
	test_xpath_elements(t, doc, `//p[string(q/a[1]) = @id]`, 2)
	test_xpath_elements(t, doc, `//p[number(q/a[1]) = @id]`, 2)
	test_xpath_elements(t, doc, `//p[contains(q/a[1], @id)]`, 2)
	test_xpath_elements(t, doc, `//p[concat(.//a[1], '-', @id) = '1-1']`, 2)
	test_xpath_eval(t, doc, `count(//p[q/a[1] = @id])`, float64(1))
}

func TestChainedPredicateOnGroupedExpression(t *testing.T) {
	test_xpath_count(t, employee_example, `(//employee)[1][false()]`, 0)
	test_xpath_count(t, employee_example, `(//employee)[2][false()]`, 0)
	test_xpath_count(t, employee_example, `(//employee)[1][@id = "2"]`, 0)
	test_xpath_elements(t, employee_example, `(//employee)[1][true()]`, 3)
	test_xpath_elements(t, employee_example, `(//employee)[1][@id = "1"]`, 3)
	test_xpath_elements(t, employee_example, `(//employee)[2][@id = "2"]`, 8)
}

// https://github.com/antchfx/xpath/pull/162
func TestPositionAfterEarlierPredicate(t *testing.T) {
	// position() counts the nodes the earlier predicate kept, as a numeric
	// predicate does.
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id != "2"][1]`, 3)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id != "2"][2]`, 13)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id != "2"][position()=1]`, 3)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id != "2"][position()=2]`, 13)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id != "1"][position()=1]`, 8)
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id != "2"][position()<2]`, 3)
	test_xpath_elements(t, employee_example, `//employee[@id != "2"][position()=2]`, 13)
	// A parenthesized node-set is numbered the same way.
	test_xpath_elements(t, employee_example, `(//employee[@id != "2"])[position()=2]`, 13)
	// A nested step keeps its own position.
	test_xpath_elements(t, employee_example, `/empinfo/employee[@id != "2"][name[position()=1]]`, 3, 13)
}

func TestPositionFunctionFollowsAxisOrder(t *testing.T) {
	// position() is the position along the axis, so [position()=n] selects
	// what [n] does.
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "a"), createElement(3, "b"), createElement(4, "a"),
		createElement(5, "c"), createElement(6, "a", createElement(7, "b"))))
	test_xpath_elements(t, doc, `/r/b/following-sibling::a[position()=1]`, 4)
	test_xpath_elements(t, doc, `/r/b/following-sibling::a[position()=2]`, 6)
	test_xpath_elements(t, doc, `/r/c/preceding-sibling::a[position()=1]`, 4)
	test_xpath_elements(t, doc, `/r/c/preceding-sibling::a[position()=2]`, 2)
	test_xpath_elements(t, doc, `/descendant::*[position()=3]`, 3)
	test_xpath_elements(t, doc, `/r/a/b/ancestor::*[position()=1]`, 6)
	test_xpath_elements(t, doc, `/r/a/b/ancestor::*[position()=2]`, 1)
}

func TestPositionAfterAnotherPredicate(t *testing.T) {
	// In a[@x][1], the position counts the a elements with an x attribute
	// for each context node, so every p contributes its first one.
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "p",
			createElement(3, "a"),
			createElementAttr(4, "a", map[string]string{"x": "1"}),
			createElementAttr(5, "a", map[string]string{"x": "2"})),
		createElement(6, "p",
			createElementAttr(7, "a", map[string]string{"x": "3"}),
			createElement(8, "a"),
			createElementAttr(9, "a", map[string]string{"x": "4"}))))
	test_xpath_elements(t, doc, `//a[@x][1]`, 4, 7)
	test_xpath_elements(t, doc, `//a[@x][2]`, 5, 9)
	test_xpath_elements(t, doc, `//a[@x][position()=1]`, 4, 7)
	test_xpath_elements(t, doc, `/r/p/a[@x][1]`, 4, 7)
	test_xpath_elements(t, doc, `//a[not(@x)][1]`, 3, 8)
	test_xpath_elements(t, doc, `//a[@x][@x][1]`, 4, 7)
	test_xpath_elements(t, doc, `//a[@x][1][@x]`, 4, 7)
	test_xpath_elements(t, doc, `//*[@x][1]`, 4, 7)
	test_xpath_count(t, doc, `//a[@x][1]/@x`, 2)
	test_xpath_eval(t, doc, `count(//a[@x][1])`, float64(2))
	// With a single context node, the position is over the whole node-set.
	test_xpath_elements(t, doc, `/descendant::a[@x][1]`, 4)
	test_xpath_elements(t, doc, `(//a[@x])[2]`, 5)
}

func TestLastAfterAnotherPredicate(t *testing.T) {
	// In a[@x][last()], last() is the number of a elements with an x
	// attribute for each context node, so every p contributes its last one.
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "p",
			createElement(3, "a"),
			createElementAttr(4, "a", map[string]string{"x": "1"}),
			createElementAttr(5, "a", map[string]string{"x": "2"})),
		createElement(6, "p",
			createElementAttr(7, "a", map[string]string{"x": "3"}),
			createElement(8, "a"),
			createElementAttr(9, "a", map[string]string{"x": "4"}))))
	test_xpath_elements(t, doc, `//a[@x][last()]`, 5, 9)
	test_xpath_elements(t, doc, `/r/p/a[@x][last()]`, 5, 9)
	test_xpath_elements(t, doc, `//a[@x][position()=last()]`, 5, 9)
	test_xpath_elements(t, doc, `//a[@x][last()-1]`, 4, 7)
	test_xpath_elements(t, doc, `//a[1][last()]`, 3, 7)
	test_xpath_elements(t, doc, `//a[@x][@x][last()]`, 5, 9)
	test_xpath_elements(t, doc, `//a[@x][last()][@x]`, 5, 9)
	test_xpath_elements(t, doc, `//a[@x][last()][1]`, 5, 9)
	test_xpath_count(t, doc, `//a[@x][last()]/@x`, 2)
	test_xpath_eval(t, doc, `count(//a[@x][last()])`, float64(2))
	// With a single context node, last() is over the whole node-set.
	test_xpath_elements(t, doc, `/descendant::a[@x][last()]`, 9)
	test_xpath_elements(t, doc, `(//a)[@x][last()]`, 9)
	test_xpath_elements(t, doc, `(//a)[@x][position()=last()]`, 9)
	test_xpath_elements(t, doc, `(//a[@x])[last()]`, 9)
	test_xpath_elements(t, doc, `(//a)[position()=last()]`, 9)
	test_xpath_elements(t, doc, `(//a)[last()-1]`, 8)
	test_xpath_elements(t, doc, `(//a)[@x][last()-1]`, 7)
	// Reverse axes count from the context node.
	test_xpath_elements(t, doc, `//a/preceding-sibling::a[@x][last()]`, 4, 7)
	test_xpath_elements(t, doc, `//a/ancestor::*[self::p or self::r][last()]`, 1)
}

func TestPositionalPredicateDocumentOrder(t *testing.T) {
	// <root>
	//   <list>
	//     <item/>
	//     <list>
	//       <item/>
	//       <item/>
	//     </list>
	//     <item/>
	//   </list>
	// </root>
	doc := createElement(0, "",
		createElement(1, "root",
			createElement(2, "list",
				createElement(3, "item"),
				createElement(4, "list",
					createElement(5, "item"),
					createElement(6, "item"),
				),
				createElement(8, "item"),
			),
		),
	)
	// The outer list is visited first, but its last item comes after the
	// last item of the inner list in document order.
	test_xpath_elements(t, doc, `//item[last()]`, 6, 8)
	test_xpath_elements(t, doc, `//item[2]`, 6, 8)
	test_xpath_elements(t, doc, `//item[position() = 2]`, 6, 8)
	test_xpath_elements(t, doc, `/root//item[last()]`, 6, 8)
	// A predicate on a parenthesized expression counts in document order
	// (XPath 1.0 section 3.3).
	test_xpath_elements(t, doc, `(//item[last()])[1]`, 6)
	test_xpath_elements(t, doc, `(//item[2])[last()]`, 8)
}

// Enough nodes for siblingIndexes, selected in another order than that of the
// document and from different levels.
func TestDocumentOrderOfManyNodes(t *testing.T) {
	var lists []*TNode
	var a, all []int
	line := 1
	for i := 0; i < 5; i++ {
		var items []*TNode
		line++
		list := line
		all = append(all, list)
		for j := 0; j < 40; j++ {
			line++
			name := "a"
			if j%3 == 1 {
				name = "b"
			} else {
				a = append(a, line)
			}
			all = append(all, line)
			items = append(items, createElement(line, name))
		}
		lists = append(lists, createElement(list, "list", items...))
	}
	doc := createElement(0, "", createElement(1, "root", lists...))

	test_xpath_elements(t, doc, `//b | //list | //a`, all...)
	test_xpath_elements(t, doc, `//a[position() > 0]`, a...)
	test_xpath_elements(t, doc, `//list[5]/a | //list[position() < 5]/a`, a...)
}

// https://github.com/antchfx/xpath/issues/195
func TestParenthesizedPositionalPredicate(t *testing.T) {
	// Parentheses around a positional predicate must not change which
	// nodes a // step selects. Each parent contributes one node.
	doc := createElement(0, "",
		createElement(1, "div",
			createElement(2, "p"),
			createElement(3, "p")),
		createElement(4, "div",
			createElement(5, "p"),
			createElement(6, "p")))
	test_xpath_elements(t, doc, `//p[number('1')]`, 2, 5)
	test_xpath_elements(t, doc, `//p[(number('1'))]`, 2, 5)
	test_xpath_elements(t, doc, `//p[last()]`, 3, 6)
	test_xpath_elements(t, doc, `//p[(last())]`, 3, 6)
	test_xpath_elements(t, doc, `//p[position()=1]`, 2, 5)
	test_xpath_elements(t, doc, `//p[(position()=1)]`, 2, 5)
}

func TestGroupPositionInPredicate(t *testing.T) {
	// In p[(a[@x])[1]], the group is evaluated again for each p, so the
	// position must start over for every context node.
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "p",
			createElement(3, "a"),
			createElementAttr(4, "a", map[string]string{"x": "1"}),
			createElementAttr(5, "a", map[string]string{"x": "2"})),
		createElement(6, "p",
			createElementAttr(7, "a", map[string]string{"x": "3"}),
			createElement(8, "a"),
			createElementAttr(9, "a", map[string]string{"x": "4"}))))
	test_xpath_elements(t, doc, `//p[(a[@x])[1]]`, 2, 6)
	test_xpath_elements(t, doc, `//p[(a[@x])[2]]`, 2, 6)
	test_xpath_elements(t, doc, `//p[(a)[position()=2]]`, 2, 6)
	test_xpath_elements(t, doc, `//p[(a[@x])[1]/@x = '3']`, 6)
	test_xpath_elements(t, doc, `//p[(a)[3]/@x = '4']`, 6)
	test_xpath_elements(t, doc, `//p[(a/@x)[1] = '3']`, 6)
	test_xpath_elements(t, doc, `//p[(.//a)[1]]`, 2, 6)
	test_xpath_elements(t, doc, `//a[(preceding-sibling::a)[1]]`, 4, 5, 8, 9)
	test_xpath_elements(t, doc, `//a[(ancestor::*)[1]]`, 3, 4, 5, 7, 8, 9)
	test_xpath_eval(t, doc, `count(//p[(a)[1]])`, float64(2))
}
