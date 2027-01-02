package xpath

import "testing"

func createComparisonDoc() *TNode {
	doc := createNode("", RootNode)
	root := doc.createChildNode("Root", ElementNode)
	nodes := []struct {
		name  string
		value string
	}{
		{name: "Low", value: "2"},
		{name: "High", value: "10"},
		{name: "Padded", value: " 14 "},
		{name: "Invalid", value: "abc"},
	}
	for _, node := range nodes {
		child := root.createChildNode(node.name, ElementNode)
		child.createChildNode(node.value, TextNode)
	}
	return doc
}

func TestXPathComparisons(t *testing.T) {
	doc := createComparisonDoc()
	tests := []struct {
		name string
		expr string
		want bool
	}{
		{name: "string number greater", expr: `'14' > 0`, want: true},
		{name: "number string less", expr: `0 < '14'`, want: true},
		{name: "string number less false", expr: `'14' < 0`, want: false},
		{name: "number string greater false", expr: `0 > '14'`, want: false},
		{name: "string number equal", expr: `'14' = 14`, want: true},
		{name: "number string equal", expr: `14 = '14'`, want: true},
		{name: "string number not equal", expr: `'14' != 15`, want: true},
		{name: "number string not equal", expr: `15 != '14'`, want: true},

		{name: "invalid string equals number", expr: `'abc' = 1`, want: false},
		{name: "number equals invalid string", expr: `1 = 'abc'`, want: false},
		{name: "invalid string differs from number", expr: `'abc' != 1`, want: true},
		{name: "number differs from invalid string", expr: `1 != 'abc'`, want: true},
		{name: "invalid string relational", expr: `'abc' < 1`, want: false},
		{name: "number invalid string relational", expr: `1 < 'abc'`, want: false},
		{name: "number trims string whitespace", expr: `number(' 14 ') = 14`, want: true},
		{name: "number invalid string is NaN", expr: `number('abc') != 1`, want: true},
		{name: "number converts true", expr: `number(true()) = 1`, want: true},
		{name: "number converts false", expr: `number(false()) = 0`, want: true},

		{name: "string relational less", expr: `'2' < '10'`, want: true},
		{name: "string relational greater", expr: `'10' > '2'`, want: true},
		{name: "string relational less or equal", expr: `'2' <= '10'`, want: true},
		{name: "string relational greater or equal", expr: `'10' >= '2'`, want: true},
		{name: "string equality stays lexical", expr: `'2' = '02'`, want: false},
		{name: "string inequality stays lexical", expr: `'2' != '02'`, want: true},

		{name: "padded node equals number", expr: `//Padded = 14`, want: true},
		{name: "number equals padded node", expr: `14 = //Padded`, want: true},
		{name: "invalid node equals number", expr: `//Invalid = 1`, want: false},
		{name: "number equals invalid node", expr: `1 = //Invalid`, want: false},
		{name: "invalid node differs from number", expr: `//Invalid != 1`, want: true},
		{name: "number differs from invalid node", expr: `1 != //Invalid`, want: true},

		{name: "node set less than string", expr: `//Low < '10'`, want: true},
		{name: "string greater than node set", expr: `'10' > //Low`, want: true},
		{name: "node set greater than string", expr: `//High > '2'`, want: true},
		{name: "string less than node set", expr: `'2' < //High`, want: true},
		{name: "node set less or equal string", expr: `//Low <= '2'`, want: true},
		{name: "string greater or equal node set", expr: `'10' >= //High`, want: true},

		{name: "node set equals number of a later node", expr: `//Root/* = 10`, want: true},
		{name: "number equals a later node in node set", expr: `10 = //Root/*`, want: true},
		{name: "number less than a later node in node set", expr: `5 < //Root/*`, want: true},
		{name: "node set equals string of a later node", expr: `//Root/* = 'abc'`, want: true},
		{name: "string equals a later node in node set", expr: `'abc' = //Root/*`, want: true},
		{name: "string equals node set lexically", expr: `'abc' = //Invalid`, want: true},
		{name: "string differs from node set lexically", expr: `'02' != //Low`, want: true},
		{name: "string matches no node in node set", expr: `'xyz' = //Root/*`, want: false},
		{name: "number differs from empty node set", expr: `1 != //Missing`, want: false},
		{name: "string differs from empty node set", expr: `'abc' != //Missing`, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MustCompile(tt.expr).Evaluate(createNavigator(doc))
			if got != tt.want {
				t.Fatalf("%s: got %v, want %v", tt.expr, got, tt.want)
			}
		})
	}
}

func TestNodeSetInequality(t *testing.T) {
	doc := createNode("", RootNode)
	root := doc.createChildNode("Root", ElementNode)
	for _, value := range []string{"2", "2", "02"} {
		root.createChildNode("Item", ElementNode).createChildNode(value, TextNode)
	}

	test_xpath_eval(t, doc, "/Root/Missing != /Root/Item", false)
	test_xpath_eval(t, doc, "/Root/Item != /Root/Missing", false)
	test_xpath_eval(t, doc, "/Root/Item != /Root/Item[1]", true)
	test_xpath_eval(t, doc, "/Root/Item[1] != /Root/Item", true)
	test_xpath_eval(t, doc, "/Root/Item != /Root/Item", true)
	test_xpath_eval(t, doc, "/Root/Item[position() < 3] != /Root/Item[position() < 3]", false)
}

func BenchmarkNodeSetInequality(b *testing.B) {
	doc := createNode("", RootNode)
	root := doc.createChildNode("Root", ElementNode)
	for i := 0; i < 256; i++ {
		root.createChildNode("Item", ElementNode).createChildNode("same", TextNode)
	}
	expr := MustCompile("/Root/Item != /Root/Item")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if expr.Evaluate(createNavigator(doc)) != false {
			b.Fatal("all values are equal")
		}
	}
}
