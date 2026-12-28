package xpath

import (
	"reflect"
	"sort"
	"testing"
)

func Test_self(t *testing.T) {
	test_xpath_elements(t, employee_example, `//name/self::*`, 4, 9, 14)
}

func Test_self_last(t *testing.T) {
	test_xpath_elements(t, employee_example, `//name/self::*[last()]`, 4, 9, 14)
	test_xpath_elements(t, employee_example, `//name/self::*[last()-1]`)
}

func Test_child(t *testing.T) {
	test_xpath_elements(t, employee_example, `//child::employee/child::email`, 6, 11, 16)
	test_xpath_elements(t, employee_example, `/empinfo/child::*`, 3, 8, 13)
	test_xpath_elements(t, employee_example, `/empinfo/child::node()`, 3, 8, 13)
	test_xpath_values(t, employee_example, `//name/child::text()`, "Opal Kole", "Max Miller", "Beccaa Moss")
}

func Test_descendant(t *testing.T) {
	test_xpath_elements(t, employee_example, `//employee/descendant::*`, 4, 5, 6, 9, 10, 11, 14, 15, 16)
	test_xpath_count(t, employee_example, `//descendant::employee`, 3)

}

func Test_descendant_or_self(t *testing.T) {
	test_xpath_tags(t, employee_example.FirstChild, `self::*`, "empinfo")
	test_xpath_elements(t, employee_example, `//employee/descendant-or-self::*`, 3, 4, 5, 6, 8, 9, 10, 11, 13, 14, 15, 16)
	test_xpath_count(t, employee_example, `//descendant-or-self::employee`, 3)
}

func Test_descendant_of_childless_node(t *testing.T) {
	// A node without children has no descendants, also when a descendant
	// step follows the descendant step.
	/*
		<r>
			<b/>
			<a><b><b/></b></a>
		</r>
	*/
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "b"),
		createElement(3, "a", createElement(4, "b", createElement(5, "b")))))
	test_xpath_elements(t, doc, `/r/b/descendant::b`)
	test_xpath_elements(t, doc, `/r/b/descendant::b//self::*`)
	test_xpath_elements(t, doc, `/r/b/descendant::*/descendant-or-self::*`)
	test_xpath_elements(t, doc, `/r/*/descendant::b//self::*`, 4, 5)
	test_xpath_eval(t, doc, `count(/r/b/descendant::*//self::node())`, float64(0))
}

func Test_descendant_last(t *testing.T) {
	// last() is the number of nodes the step selects on the axis of the
	// context node (XPath 1.0 section 2.4).
	test_xpath_elements(t, employee_example, `//employee/descendant::*[last()]`, 6, 11, 16)
	test_xpath_elements(t, employee_example, `//employee/descendant::*[last()-1]`, 5, 10, 15)
	test_xpath_elements(t, employee_example, `/empinfo/descendant-or-self::*[last()]`, 16)
	test_xpath_elements(t, employee_example, `//employee[@id=2]/descendant-or-self::*[last()-3]`, 8)
}

func Test_descendant_position_after_predicate(t *testing.T) {
	// On the descendant axis, a positional predicate after another predicate
	// counts the nodes the first predicate keeps over the whole axis, not
	// separately for each depth.
	/*
		<r>
			<p><b id="1"/><b id="2"/></p>
			<p><b id="3"/><q><b id="4"/><b id="5"/></q></p>
		</r>
	*/
	b := func(line int, id string) *TNode {
		return createElementAttr(line, "b", map[string]string{"id": id})
	}
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "p", b(3, "1"), b(4, "2")),
		createElement(5, "p", b(6, "3"), createElement(7, "q", b(8, "4"), b(9, "5")))))
	test_xpath_elements(t, doc, `/r/descendant::b[@id][4]`, 8)
	test_xpath_elements(t, doc, `/r/descendant::b[@id][3]`, 6)
	test_xpath_elements(t, doc, `/r/descendant::*[@id][position()=5]`, 9)
	test_xpath_elements(t, doc, `/r/descendant-or-self::*[true()][6]`, 6)
	test_xpath_elements(t, doc, `/r/descendant::b[@id][last()]`, 9)
	// "//" still counts the position for each parent.
	test_xpath_elements(t, doc, `/r//b[@id][1]`, 3, 6, 8)
	test_xpath_elements(t, doc, `/r//b[@id][2]`, 4, 9)
}

func Test_descendant_or_self_node_test(t *testing.T) {
	// "//step" expands to descendant-or-self::node()/step, but an explicit
	// descendant-or-self step with a name test is a different expression: the
	// node test decides which nodes the following step starts from.
	for _, tt := range []struct {
		expr string
		want float64
	}{
		{`count(descendant-or-self::collaborator/*)`, 0},
		{`count(descendant-or-self::empty/*)`, 0},
		{`count(descendant-or-self::name/*)`, 0},
		{`count(descendant-or-self::designation/*)`, 0},
		{`count(descendant-or-self::collaborator/name)`, 0},
		{`count(descendant-or-self::employee/*)`, 9},
		{`count(descendant-or-self::employee/name)`, 3},
		{`count(descendant-or-self::employee/email)`, 3},
		{`count(descendant-or-self::name/text())`, 3},
		// The node() node test is the universal one and keeps the "//" meaning.
		{`count(descendant-or-self::node()/*)`, 13},
		{`count(descendant-or-self::node())`, 23},
		{`count(descendant-or-self::*)`, 13},
	} {
		test_xpath_eval(t, employee_example, tt.expr, tt.want)
	}

	test_xpath_elements(t, employee_example, `descendant-or-self::name/*`)
	test_xpath_elements(t, employee_example, `descendant-or-self::employee/name`, 4, 9, 14)
	test_xpath_values(t, employee_example, `descendant-or-self::employee/name`, "Opal Kole", "Max Miller", "Beccaa Moss")
}

func Test_ancestor(t *testing.T) {
	test_xpath_tags(t, employee_example, `//employee/ancestor::*`, "empinfo")
	test_xpath_tags(t, employee_example, `//employee/ancestor::empinfo`, "empinfo")
	// Test Panic
	//test_xpath_elements(t, employee_example, `//ancestor::name`, 4, 9, 14)
}

func Test_ancestor_predicate(t *testing.T) {
	doc := createElement(0, "",
		createElement(1, "html",
			createElement(2, "body",
				createElement(3, "h1"),
				createElement(4, "section",
					createElement(5, "div",
						createElement(6, "section",
							createElement(7, "div",
								createElement(8, "span"),
							),
						),
					),
				),
				createElement(9, "section",
					createElement(10, "div",
						createElement(11, "section",
							createElement(12, "div",
								createElement(13, "span"),
							),
						),
					),
				),
			),
		),
	)

	test_xpath_elements(t, doc, `//span/ancestor::*`, 7, 6, 5, 4, 2, 1, 12, 11, 10, 9)
	test_xpath_elements(t, doc, `//span/ancestor::section`, 6, 4, 11, 9)
	test_xpath_elements(t, doc, `//span/ancestor::section[1]`, 6, 11)
	test_xpath_elements(t, doc, `//span/ancestor::section[2]`, 4, 9)
}

func Test_ancestor_predicate_chain(t *testing.T) {
	doc := createElement(0, "",
		createElement(1, "html",
			createElementAttr(2, "body", map[string]string{"itemscope": "", "itemtype": "Article"},
				createElement(3, "section",
					createElementAttr(4, "span", map[string]string{"itemprop": "author"}),
					createElementAttr(5, "div", map[string]string{"itemscope": "", "itemtype": "Comment"},
						createElementAttr(6, "span", map[string]string{"itemprop": "author"}),
						createElement(7, "div",
							createElementAttr(8, "span", map[string]string{"itemprop": "author"}),
						),
					),
				),
			),
		),
	)

	// Find elements marked as "author" property whose closest "itemscope" ancestor is of "Comment" type.
	// This should find "span" elements on lines 6 and 8, but not line 4 since that one is under "Article".
	test_xpath_elements(t, doc, `//*[@itemprop="author"][ancestor::*[@itemscope][1][@itemtype="Comment"]]`, 6, 8)
}

func Test_ancestor_or_self(t *testing.T) {
	// Expected the value is [2, 3, 8, 13], but got [3, 2, 8, 13]
	test_xpath_elements(t, employee_example, `//employee/ancestor-or-self::*`, 3, 2, 8, 13)
	test_xpath_elements(t, employee_example, `//name/ancestor-or-self::employee`, 3, 8, 13)
}

func Test_ancestor_last(t *testing.T) {
	test_xpath_elements(t, employee_example, `//name/ancestor::*[last()]`, 2)
	test_xpath_elements(t, employee_example, `//name/ancestor::*[last()-1]`, 3, 8, 13)
	test_xpath_elements(t, employee_example, `//name/ancestor-or-self::*[last()]`, 2)
	test_xpath_elements(t, employee_example, `//name/ancestor-or-self::*[last()-2]`, 4, 9, 14)
}

func Test_parent(t *testing.T) {
	test_xpath_elements(t, employee_example, `//name/parent::*`, 3, 8, 13)
	test_xpath_elements(t, employee_example, `//name/parent::employee`, 3, 8, 13)
}

func Test_parent_last(t *testing.T) {
	test_xpath_elements(t, employee_example, `//name/parent::*[last()]`, 3, 8, 13)
	test_xpath_elements(t, employee_example, `//name/parent::*[last()-1]`)
}

func Test_parent_no_duplicates(t *testing.T) {
	// Each employee has three element children, but a node-set holds each
	// parent once. selectNodes removes duplicates itself, so check count()
	// and the raw iterator.
	for _, expr := range []string{
		`//employee/*/..`,
		`//employee/*/parent::*`,
		`//employee/*/parent::*[1]`,
		`//employee/*/ancestor::*[1]`,
	} {
		test_xpath_eval(t, employee_example, `count(`+expr+`)`, float64(3))
		lines := []int{}
		for _, n := range iterateNodes(Select(createNavigator(employee_example), expr)) {
			lines = append(lines, n.lines)
		}
		if !reflect.DeepEqual(lines, []int{3, 8, 13}) {
			t.Fatalf("%s: expected lines [3 8 13], got %v", expr, lines)
		}
	}
}

func Test_axes_no_duplicates(t *testing.T) {
	// The axes of different input nodes overlap, but a node-set holds each
	// node once. selectNodes removes duplicates itself, so check count() and
	// the raw iterator.
	for _, tt := range []struct {
		expr  string
		lines []int
	}{
		{`//*//email`, []int{6, 11, 16}},
		{`//*/descendant::email`, []int{6, 11, 16}},
		{`//*/descendant-or-self::email`, []int{6, 11, 16}},
		{`//employee/following-sibling::*`, []int{8, 13}},
		{`//employee/preceding-sibling::*`, []int{3, 8}},
		{`//name/following::email`, []int{6, 11, 16}},
		{`//email/preceding::name`, []int{4, 9, 14}},
	} {
		test_xpath_eval(t, employee_example, `count(`+tt.expr+`)`, float64(len(tt.lines)))
		lines := []int{}
		for _, n := range iterateNodes(Select(createNavigator(employee_example), tt.expr)) {
			lines = append(lines, n.lines)
		}
		sort.Ints(lines)
		if !reflect.DeepEqual(lines, tt.lines) {
			t.Fatalf("%s: expected lines %v, got %v", tt.expr, tt.lines, lines)
		}
	}
}

func Test_attribute(t *testing.T) {
	test_xpath_values(t, employee_example, `//attribute::id`, "1", "2", "3")
	test_xpath_count(t, employee_example, `//attribute::*`, 9)
	test_xpath_count(t, employee_example, `//attribute::*[1]`, 7)

	// test failed(random): the return values is expected but the order of value is random.
	//test_xpath_tags(t, employee_example, `//attribute::*`, "id", "discipline", "experience", "id", "from", "discipline", "experience", "id", "discipline")

}

func Test_attribute_position(t *testing.T) {
	// The attributes are added in a fixed order: employee_example fills them from a map.
	item1 := createElement(2, "item")
	item1.addAttribute("a", "1")
	item1.addAttribute("b", "2")
	item1.addAttribute("c", "3")
	item2 := createElement(3, "item")
	item2.addAttribute("a", "4")
	item2.addAttribute("b", "5")
	item3 := createElement(4, "item")
	item3.addAttribute("c", "6")
	doc := createElement(0, "", createElement(1, "root", item1, item2, item3))

	test_xpath_values(t, doc, `/root/item[1]/@*[1]`, "1")
	test_xpath_values(t, doc, `/root/item[1]/@*[2]`, "2")
	test_xpath_values(t, doc, `/root/item[1]/attribute::*[3]`, "3")
	test_xpath_values(t, doc, `/root/item[1]/@*[position()=2]`, "2")
	test_xpath_values(t, doc, `/root/item[1]/@*[position()>1]`, "2", "3")
	test_xpath_values(t, doc, `/root/item/@*[1]`, "1", "4", "6")
	test_xpath_values(t, doc, `/root/item/@*[2]`, "2", "5")
	test_xpath_values(t, doc, `/root/item/@b[1]`, "2", "5")

	// last() counts the attributes of the context element, not the one
	// attribute the iterator happens to be standing on.
	test_xpath_values(t, doc, `/root/item[1]/@*[last()]`, "3")
	test_xpath_values(t, doc, `/root/item/@*[last()]`, "3", "5", "6")
	test_xpath_values(t, doc, `/root/item[1]/@*[position()=last()]`, "3")
	test_xpath_values(t, doc, `/root/item/@*[last()]`, "3", "5", "6")
	test_xpath_values(t, doc, `/root/item/@*[last()-1]`, "2", "4")
}

func Test_attribute_of_attribute(t *testing.T) {
	item := createElement(2, "item")
	item.addAttribute("a", "1")
	item.addAttribute("b", "2")
	item.addAttribute("c", "3")
	doc := createElement(0, "", createElement(1, "root", item))

	// An attribute node has no attributes.
	test_xpath_count(t, doc, `/root/item/@a/@*`, 0)
	test_xpath_count(t, doc, `/root/item/@a/attribute::*`, 0)
	test_xpath_count(t, doc, `/root/item/@b/@c`, 0)
	test_xpath_count(t, doc, `/root/item/@*/@*`, 0)
	test_xpath_count(t, doc, `/root/item/@a/self::node()/@*`, 0)
	test_xpath_eval(t, doc, `count(/root/item/@a/@*)`, float64(0))
	test_xpath_eval(t, doc, `boolean(/root/item/@a/@*)`, false)
	test_xpath_values(t, doc, `/root/item/@a/parent::*/@c`, "3")
}

func Test_following(t *testing.T) {
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*`, 8, 9, 10, 11, 13, 14, 15, 16)
}

func TestAxisTraversalKeepsPredicateContext(t *testing.T) {
	for _, tc := range []struct {
		expr string
		want []int
	}{
		// The employees have distinct IDs, so neither axis can contain a match.
		{`//employee[following::employee/@id = @id]`, nil},
		{`//employee[preceding::employee/@id = @id]`, nil},
		{`//employee[following::employee/@id > @id]`, []int{3, 8}},
		{`//employee[preceding::employee/@id < @id]`, []int{8, 13}},
		{`//employee[count(following::employee) = 3 - @id]`, []int{3, 8, 13}},
		{`//employee[count(preceding::employee) = @id - 1]`, []int{3, 8, 13}},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			test_xpath_elements(t, employee_example, tc.expr, tc.want...)
		})
	}
}

func Test_following_position(t *testing.T) {
	// Positions count across all the following nodes of the context node,
	// not from 1 again in each following subtree.
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*[1]`, 8)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*[2]`, 9)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*[5]`, 13)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*[position()=8]`, 16)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*[position()>6]`, 15, 16)
}

func Test_following_last(t *testing.T) {
	// last() is the number of nodes the step selects on the axis of the
	// context node (XPath 1.0 section 2.4).
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*[last()]`, 16)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*[last()-1]`, 15)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::*[position()>last()-2]`, 15, 16)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following::employee[last()]`, 13)
	test_xpath_count(t, employee_example, `//employee[@id=1]/following::*[last()=8]`, 8)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following-sibling::*[last()]`, 13)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following-sibling::*[last()-1]`, 8)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following-sibling::*[position()<last()]`, 8)
	test_xpath_elements(t, employee_example, `//employee[@id=2]/following-sibling::*[last()]`, 13)
	test_xpath_elements(t, employee_example, `//employee/name/following-sibling::*[last()]`, 6, 11, 16)
}

func Test_following_sibling(t *testing.T) {
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following-sibling::*`, 8, 13)
	test_xpath_elements(t, employee_example, `//employee[@id=1]/following-sibling::employee`, 8, 13)
}

func Test_preceding(t *testing.T) {
	//testXPath3(t, html, "//li[last()]/preceding-sibling::*[2]", selectNode(html, "//li[position()=2]"))
	//testXPath3(t, html, "//li/preceding::*[1]", selectNode(html, "//h1"))
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding::*`, 11, 10, 9, 8, 6, 5, 4, 3)
}

func Test_preceding_position(t *testing.T) {
	// preceding is a reverse axis, so positions count back from the context node.
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding::*[1]`, 11)
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding::*[4]`, 8)
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding::*[position()<3]`, 10, 11)
	test_xpath_elements(t, employee_example, `//employee[@id=3]/name/preceding::*[5]`, 6)
}

func Test_preceding_last(t *testing.T) {
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding::*[last()]`, 3)
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding::*[last()-1]`, 4)
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding-sibling::*[last()]`, 3)
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding-sibling::*[last()-1]`, 8)
	test_xpath_elements(t, employee_example, `//employee/email/preceding-sibling::*[last()]`, 4, 9, 14)
}

func Test_preceding_sibling(t *testing.T) {
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding-sibling::*`, 8, 3)
}

func Test_namespace(t *testing.T) {
	// TODO
}

func TestReverseAxisNodeSetScalarOrder(t *testing.T) {
	doc := createNode("", RootNode)
	root := doc.createChildNode("root", ElementNode)
	root.NamespaceURL = "urn:outer"
	root.createChildNode("10", TextNode)
	parent := root.createChildNode("parent", ElementNode)
	parent.NamespaceURL = "urn:inner"
	parent.createChildNode("200", TextNode)
	parent.createChildNode("leaf", ElementNode)
	root.createChildNode("value", ElementNode).createChildNode("1", TextNode)
	root.createChildNode("value", ElementNode).createChildNode("2", TextNode)
	for _, tc := range []struct {
		expr string
		want interface{}
	}{
		{`name(//leaf/ancestor::*)`, "root"},
		{`local-name(//leaf/ancestor::*)`, "root"},
		{`string(//leaf/ancestor::*)`, "10"},
		{`number(//leaf/ancestor::*)`, float64(10)},
		{`concat('value:', //leaf/ancestor::*)`, "value:10"},
		{`name(//leaf/ancestor::*[1])`, "parent"},
		{`namespace-uri(//leaf/ancestor::*)`, "urn:outer"},
		{`string-length(//leaf/ancestor::*)`, float64(2)},
		{`name((//leaf/ancestor::*))`, "root"},
		{`name((((//leaf/ancestor::*))))`, "root"},
		{`name(//leaf/ancestor::*[position()>0])`, "root"},
		{`string(reverse(//value))`, "2"},
		{`normalize-space(//leaf/ancestor::*)`, "10"},
		{`substring(//leaf/ancestor::*,1)`, "10"},
		{`substring-before(//leaf/ancestor::*, '0')`, "1"},
		{`substring-after(//leaf/ancestor::*, '1')`, "0"},
		{`matches(//leaf/ancestor::*, '^10$')`, true},
		{`ends-with(//leaf/ancestor::*, '10')`, true},
		{`contains(//leaf/ancestor::*, '10')`, true},
		{`string-join(//leaf/ancestor::*, //leaf/ancestor::*)`, "2001010"},
	} {
		t.Run(tc.expr, func(t *testing.T) { test_xpath_eval(t, doc, tc.expr, tc.want) })
	}
}

func TestNestedInputNodeSetScalarOrder(t *testing.T) {
	// <root id="0">
	//   <div id="1"><div id="2"><p>10</p><b/></div><p>20</p></div>
	//   <div id="3"><p>30</p></div>
	// </root>
	doc := createNode("", RootNode)
	add := func(parent *TNode, name, id string) *TNode {
		n := parent.createChildNode(name, ElementNode)
		n.addAttribute("id", id)
		return n
	}
	root := add(doc, "root", "0")
	outer := add(root, "div", "1")
	inner := add(outer, "div", "2")
	inner.createChildNode("p", ElementNode).createChildNode("10", TextNode)
	inner.createChildNode("b", ElementNode)
	outer.createChildNode("p", ElementNode).createChildNode("20", TextNode)
	add(root, "div", "3").createChildNode("p", ElementNode).createChildNode("30", TextNode)

	for _, tc := range []struct {
		expr string
		want interface{}
	}{
		// The outer div's own p comes after the p of the div inside it.
		{`string(//div/p)`, "10"},
		{`string((//div/p))`, "10"},
		{`string(//div/p[. > 1])`, "10"},
		{`string(//div/p/text())`, "10"},
		{`number(//div/p)`, float64(10)},
		{`//div/p + 1`, float64(11)},
		{`concat(//div/p, '!')`, "10!"},
		{`count(//div[string(//div/p) = '10'])`, float64(3)},
		// Parents, attributes and siblings of nodes with different depths.
		{`string(//p/../@id)`, "1"},
		{`name(//b/ancestor::*/*)`, "div"},
		{`string(//b/ancestor::*/@id)`, "0"},
		{`string(//b/ancestor::*/p)`, "10"},
		{`name(//div/following-sibling::*)`, "p"},
		// These select their first node first.
		{`string(/root/div/p)`, "20"},
		{`string(//div//p)`, "10"},
		{`string(//b/../@id)`, "2"},
		{`string(reverse(//p))`, "30"},
	} {
		t.Run(tc.expr, func(t *testing.T) { test_xpath_eval(t, doc, tc.expr, tc.want) })
	}
}

func TestReverseAxisGroupPosition(t *testing.T) {
	// A predicate on a parenthesized expression filters the node-set in
	// document order, even when the expression ends with a reverse axis
	// (XPath 1.0 section 3.3).
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/name/ancestor::*)[1]`, 2)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/name/ancestor::*)[last()]`, 13)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/name/ancestor-or-self::*)[1]`, 2)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/name/ancestor-or-self::*)[last()]`, 14)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/preceding::*)[1]`, 3)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/preceding::*)[position()<3]`, 3, 4)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/preceding::*)[last()]`, 11)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/preceding-sibling::*)[1]`, 3)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/preceding-sibling::*)[last()]`, 8)
	test_xpath_elements(t, employee_example, `(//email/preceding-sibling::*)[1]`, 4)
	test_xpath_elements(t, employee_example, `(//employee[@id=3]/preceding-sibling::*)`, 3, 8)
	test_xpath_elements(t, employee_example, `//employee[(preceding-sibling::employee)[1][@id=1]]`, 8, 13)
	// Without the parentheses, the predicate counts along the reverse axis.
	test_xpath_elements(t, employee_example, `//employee[@id=3]/name/ancestor::*[1]`, 13)
	test_xpath_elements(t, employee_example, `//employee[@id=3]/preceding-sibling::*[1]`, 8)
}

func TestScalarReverseAxisResetsPerContext(t *testing.T) {
	doc := createNode("", RootNode)
	root := doc.createChildNode("root", ElementNode)
	root.createChildNode("10", TextNode)
	for _, value := range []string{"20", "30"} {
		parent := root.createChildNode("parent", ElementNode)
		parent.createChildNode(value, TextNode)
		parent.createChildNode("leaf", ElementNode)
	}
	expr := MustCompile(`//leaf[string(ancestor::*)='10' and number(ancestor::*)=10 and name(ancestor::*[1])='parent']`)
	for i := 0; i < 3; i++ {
		it := expr.Select(createNavigator(doc))
		count := 0
		for it.MoveNext() {
			count++
		}
		if count != 2 {
			t.Errorf("evaluation%d matched%d contexts, want2", i, count)
		}
	}
	test_xpath_eval(t, doc, `string(//missing/ancestor::*)`, "")
}

func Test_descendant_predicate_before_descendant_step(t *testing.T) {
	// A predicate on a descendant step is applied to every node of the step,
	// also when a descendant step follows and visits the subtrees of those
	// nodes. A node the predicate drops does not hide its own subtree.
	/*
		<r>
			<a><b id="1"><c/></b></a>
			<d/>
		</r>
	*/
	doc := createElement(0, "", createElement(1, "r",
		createElement(2, "a", createElementAttr(3, "b", map[string]string{"id": "1"}, createElement(4, "c"))),
		createElement(5, "d")))
	test_xpath_elements(t, doc, `/r/descendant::*[@id]//c`, 4)
	test_xpath_elements(t, doc, `/r/descendant::*[@id]/descendant::*`, 4)
	test_xpath_elements(t, doc, `/r/descendant-or-self::*[@id]/descendant-or-self::*`, 3, 4)
	test_xpath_elements(t, doc, `/r/descendant::*[not(self::a)]//c`, 4)
	test_xpath_eval(t, doc, `count(/r/descendant::*[@id]//c)`, float64(1))
	// The position counts every node of the step.
	test_xpath_elements(t, doc, `/r/descendant::*[2]/descendant-or-self::*`, 3, 4)
	test_xpath_elements(t, doc, `/r/descendant-or-self::*[3]//*`, 4)
	test_xpath_elements(t, doc, `/r/descendant-or-self::*[last()]//*`)
	test_xpath_elements(t, doc, `/r/descendant-or-self::node()[last()]//*`)
}
