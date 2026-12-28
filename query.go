package xpath

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"reflect"
	"sort"
	"sync"
)

// The return type of the XPath expression.
type resultType int

var xpathResultType = struct {
	Boolean resultType
	// A numeric value
	Number resultType
	String resultType
	// A node collection.
	NodeSet resultType
	// Any of the XPath node types.
	Any resultType
}{
	Boolean: 0,
	Number:  1,
	String:  2,
	NodeSet: 3,
	Any:     4,
}

type queryProp int

var queryProps = struct {
	None     queryProp
	Position queryProp
	Count    queryProp
	Cached   queryProp
	Reverse  queryProp
	Merge    queryProp
}{
	None:     0,
	Position: 1,
	Count:    2,
	Cached:   4,
	Reverse:  8,
	Merge:    16,
}

type iterator interface {
	Current() NodeNavigator
}

// An XPath query interface.
type query interface {
	// Select traversing iterator returns a query matched node NodeNavigator.
	Select(iterator) NodeNavigator

	// Evaluate evaluates query and returns values of the current query.
	Evaluate(iterator) interface{}

	Clone() query

	// ValueType returns the value type of the current query.
	ValueType() resultType

	Properties() queryProp
}

// nopQuery is an empty query that always return nil for any query.
type nopQuery struct{}

func (nopQuery) Select(iterator) NodeNavigator { return nil }

func (nopQuery) Evaluate(iterator) interface{} { return nil }

func (nopQuery) Clone() query { return nopQuery{} }

func (nopQuery) ValueType() resultType { return xpathResultType.NodeSet }

func (nopQuery) Properties() queryProp {
	return queryProps.Merge | queryProps.Position | queryProps.Count | queryProps.Cached
}

// contextQuery is returns current node on the iterator object query.
type contextQuery struct {
	count int
}

func (c *contextQuery) Select(t iterator) NodeNavigator {
	if c.count > 0 {
		return nil
	}
	c.count++
	return t.Current().Copy()
}

func (c *contextQuery) Evaluate(iterator) interface{} {
	c.count = 0
	return c
}

func (c *contextQuery) Clone() query {
	return &contextQuery{}
}

func (c *contextQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (c *contextQuery) Properties() queryProp {
	return queryProps.Merge | queryProps.Position | queryProps.Count | queryProps.Cached
}

type absoluteQuery struct {
	count int
}

func (a *absoluteQuery) Select(t iterator) (n NodeNavigator) {
	if a.count > 0 {
		return
	}
	a.count++
	n = t.Current().Copy()
	n.MoveToRoot()
	return
}

func (a *absoluteQuery) Evaluate(t iterator) interface{} {
	a.count = 0
	return a
}

func (a *absoluteQuery) Clone() query {
	return &absoluteQuery{}
}

func (a *absoluteQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (a *absoluteQuery) Properties() queryProp {
	return queryProps.Merge | queryProps.Position | queryProps.Count | queryProps.Cached
}

// ancestorQuery is an XPath ancestor node query.(ancestor::*|ancestor-self::*)
type ancestorQuery struct {
	name     string
	iterator func() NodeNavigator
	table    map[uint64]bool
	pos      int
	context  NodeNavigator
	size     int

	Self      bool
	Input     query
	Predicate func(NodeNavigator) bool
}

func (a *ancestorQuery) Select(t iterator) NodeNavigator {
	for {
		if a.iterator == nil {
			node := a.Input.Select(t)
			if node == nil {
				return nil
			}
			// Reset position for a new input context node
			a.pos = 0
			first := true
			node = node.Copy()
			a.context = node.Copy()
			a.size = -1
			a.iterator = func() NodeNavigator {
				if first {
					first = false
					if a.Self && a.Predicate(node) {
						return node
					}
				}
				for node.MoveToParent() {
					if a.Predicate(node) {
						return node
					}
				}
				return nil
			}
		}

		for node := a.iterator(); node != nil; node = a.iterator() {
			if firstVisit(&a.table, node) {
				// Increase position for each matched node in current input context
				a.pos++
				return node
			}
		}
		a.iterator = nil
	}
}

func (a *ancestorQuery) Evaluate(t iterator) interface{} {
	a.Input.Evaluate(t)
	a.iterator = nil
	// Reset the table when re-evaluating to ensure clean state
	a.table = nil
	return a
}

func (a *ancestorQuery) Test(n NodeNavigator) bool {
	return a.Predicate(n)
}

func (a *ancestorQuery) Clone() query {
	return &ancestorQuery{name: a.name, Self: a.Self, Input: a.Input.Clone(), Predicate: a.Predicate}
}

func (a *ancestorQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (a *ancestorQuery) Properties() queryProp {
	return queryProps.Position | queryProps.Count | queryProps.Cached | queryProps.Merge | queryProps.Reverse
}

// position returns the ordinal of the current matched node within the axis
// traversal for the current input context node. This is required so numeric
// predicates like [1] or [2] on the ancestor axis resolve in axis order.
func (a *ancestorQuery) position() int {
	return a.pos
}

// contextSize returns the number of nodes the query selects on the
// ancestor or ancestor-or-self axis of the current context node.
func (a *ancestorQuery) contextSize() int {
	if a.context == nil {
		return 0
	}
	if a.size >= 0 {
		return a.size
	}
	a.size = 0
	node := a.context.Copy()
	if a.Self && a.Predicate(node) {
		a.size++
	}
	for node.MoveToParent() {
		if a.Predicate(node) {
			a.size++
		}
	}
	return a.size
}

// attributeQuery is an XPath attribute node query.(@*)
type attributeQuery struct {
	name     string
	posit    int
	iterator func() NodeNavigator
	context  NodeNavigator
	size     int

	Input     query
	Predicate func(NodeNavigator) bool
}

func (a *attributeQuery) Select(t iterator) NodeNavigator {
	for {
		if a.iterator == nil {
			a.posit = 0
			node := a.Input.Select(t)
			if node == nil {
				return nil
			}
			if node.NodeType() == AttributeNode {
				// An attribute node has no attributes.
				continue
			}
			node = node.Copy()
			a.context = node.Copy()
			a.size = -1
			a.iterator = func() NodeNavigator {
				for {
					onAttr := node.MoveToNextAttribute()
					if !onAttr {
						return nil
					}
					if a.Predicate(node) {
						return node
					}
				}
			}
		}

		if node := a.iterator(); node != nil {
			a.posit++
			return node
		}
		a.iterator = nil
	}
}

func (a *attributeQuery) Evaluate(t iterator) interface{} {
	a.Input.Evaluate(t)
	a.iterator = nil
	return a
}

func (a *attributeQuery) Test(n NodeNavigator) bool {
	return a.Predicate(n)
}

func (a *attributeQuery) Clone() query {
	return &attributeQuery{name: a.name, Input: a.Input.Clone(), Predicate: a.Predicate}
}

func (a *attributeQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (a *attributeQuery) Properties() queryProp {
	return queryProps.Merge
}

// position returns a position of current NodeNavigator.
func (a *attributeQuery) position() int {
	return a.posit
}

// contextSize returns the number of nodes the query selects on the
// attribute axis of the current context node.
func (a *attributeQuery) contextSize() int {
	if a.context == nil {
		return 0
	}
	if a.size >= 0 {
		return a.size
	}
	a.size = 0
	node := a.context.Copy()
	for node.MoveToNextAttribute() {
		if a.Predicate(node) {
			a.size++
		}
	}
	return a.size
}

// childQuery is an XPath child node query.(child::*)
type childQuery struct {
	name     string
	posit    int
	iterator func() NodeNavigator

	Input     query
	Predicate func(NodeNavigator) bool
}

func (c *childQuery) Select(t iterator) NodeNavigator {
	for {
		if c.iterator == nil {
			c.posit = 0
			node := c.Input.Select(t)
			if node == nil {
				return nil
			}
			node = node.Copy()
			first := true
			c.iterator = func() NodeNavigator {
				for {
					if (first && !node.MoveToChild()) || (!first && !node.MoveToNext()) {
						return nil
					}
					first = false
					if c.Predicate(node) {
						return node
					}
				}
			}
		}

		if node := c.iterator(); node != nil {
			c.posit++
			return node
		}
		c.iterator = nil
	}
}

func (c *childQuery) Evaluate(t iterator) interface{} {
	c.Input.Evaluate(t)
	c.iterator = nil
	return c
}

func (c *childQuery) Test(n NodeNavigator) bool {
	return c.Predicate(n)
}

func (c *childQuery) Clone() query {
	return &childQuery{name: c.name, Input: c.Input.Clone(), Predicate: c.Predicate}
}

func (c *childQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (c *childQuery) Properties() queryProp {
	return queryProps.Merge
}

// position returns a position of current NodeNavigator.
func (c *childQuery) position() int {
	return c.posit
}

type cachedChildQuery struct {
	name     string
	posit    int
	iterator func() NodeNavigator

	Input     query
	Predicate func(NodeNavigator) bool
}

func (c *cachedChildQuery) Select(t iterator) NodeNavigator {
	for {
		if c.iterator == nil {
			c.posit = 0
			node := c.Input.Select(t)
			if node == nil {
				return nil
			}
			node = node.Copy()
			first := true
			c.iterator = func() NodeNavigator {
				for {
					if (first && !node.MoveToChild()) || (!first && !node.MoveToNext()) {
						return nil
					}
					first = false
					if c.Predicate(node) {
						return node
					}
				}
			}
		}

		if node := c.iterator(); node != nil {
			c.posit++
			return node
		}
		c.iterator = nil
	}
}

func (c *cachedChildQuery) Evaluate(t iterator) interface{} {
	c.Input.Evaluate(t)
	c.iterator = nil
	return c
}

func (c *cachedChildQuery) position() int {
	return c.posit
}

func (c *cachedChildQuery) Test(n NodeNavigator) bool {
	return c.Predicate(n)
}

func (c *cachedChildQuery) Clone() query {
	return &childQuery{name: c.name, Input: c.Input.Clone(), Predicate: c.Predicate}
}

func (c *cachedChildQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (c *cachedChildQuery) Properties() queryProp {
	return queryProps.Merge
}

// descendantQuery is an XPath descendant node query.(descendant::* | descendant-or-self::*)
type descendantQuery struct {
	name     string
	iterator func() NodeNavigator
	posit    int
	level    int
	table    map[uint64]bool
	context  NodeNavigator
	size     int

	Self      bool
	Input     query
	Predicate func(NodeNavigator) bool
}

func (d *descendantQuery) Select(t iterator) NodeNavigator {
	for {
		if d.iterator == nil {
			d.posit = 0
			node := d.Input.Select(t)
			if node == nil {
				return nil
			}
			node = node.Copy()
			d.context = node.Copy()
			d.size = -1
			d.level = 0
			first := true
			d.iterator = func() NodeNavigator {
				if first {
					first = false
					if d.Self && d.Predicate(node) {
						return node
					}
				}

				for {
					if node.MoveToChild() {
						d.level = d.level + 1
					} else {
						for {
							if d.level == 0 {
								return nil
							}
							if node.MoveToNext() {
								break
							}
							node.MoveToParent()
							d.level = d.level - 1
						}
					}
					if d.Predicate(node) {
						return node
					}
				}
			}
		}

		for node := d.iterator(); node != nil; node = d.iterator() {
			if firstVisit(&d.table, node) {
				d.posit++
				return node
			}
		}
		d.iterator = nil
	}
}

func (d *descendantQuery) Evaluate(t iterator) interface{} {
	d.Input.Evaluate(t)
	d.iterator = nil
	d.table = nil
	return d
}

func (d *descendantQuery) Test(n NodeNavigator) bool {
	return d.Predicate(n)
}

// position returns a position of current NodeNavigator.
func (d *descendantQuery) position() int {
	return d.posit
}

// contextSize returns the number of nodes the query selects on the
// descendant or descendant-or-self axis of the current context node.
func (d *descendantQuery) contextSize() int {
	if d.context == nil {
		return 0
	}
	if d.size >= 0 {
		return d.size
	}
	d.size = 0
	node := d.context.Copy()
	if d.Self && d.Predicate(node) {
		d.size++
	}
	level := 0
	for {
		if node.MoveToChild() {
			level++
		} else {
			for level > 0 && !node.MoveToNext() {
				node.MoveToParent()
				level--
			}
			if level == 0 {
				return d.size
			}
		}
		if d.Predicate(node) {
			d.size++
		}
	}
}

func (d *descendantQuery) Clone() query {
	return &descendantQuery{name: d.name, Self: d.Self, Input: d.Input.Clone(), Predicate: d.Predicate}
}

func (d *descendantQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (d *descendantQuery) Properties() queryProp {
	return queryProps.Merge
}

// followingQuery is an XPath following node query.(following::*|following-sibling::*)
type followingQuery struct {
	posit    int
	iterator func() NodeNavigator
	table    map[uint64]bool
	context  NodeNavigator
	size     int

	Input     query
	Sibling   bool // The matching sibling node of current node.
	Predicate func(NodeNavigator) bool
}

func (f *followingQuery) Select(t iterator) NodeNavigator {
	for {
		if f.iterator == nil {
			f.posit = 0
			node := f.Input.Select(t)
			if node == nil {
				return nil
			}
			node = node.Copy()
			f.context = node.Copy()
			f.size = -1
			if f.Sibling {
				f.iterator = func() NodeNavigator {
					for {
						if !node.MoveToNext() {
							return nil
						}
						if f.Predicate(node) {
							f.posit++
							return node
						}
					}
				}
			} else {
				// Traverse each subtree without moving the caller's context node.
				subtree := iteratorFunc(func() NodeNavigator { return node })
				var q *descendantQuery // descendant query
				f.iterator = func() NodeNavigator {
					for {
						if q == nil {
							for !node.MoveToNext() {
								if !node.MoveToParent() {
									return nil
								}
							}
							q = &descendantQuery{
								Self:      true,
								Input:     &contextQuery{},
								Predicate: f.Predicate,
							}
						}
						if node := q.Select(subtree); node != nil {
							f.posit++
							return node
						}
						q = nil
					}
				}
			}
		}

		for node := f.iterator(); node != nil; node = f.iterator() {
			if firstVisit(&f.table, node) {
				return node
			}
		}
		f.iterator = nil
	}
}

func (f *followingQuery) Evaluate(t iterator) interface{} {
	f.Input.Evaluate(t)
	f.iterator = nil
	f.posit = 0
	f.table = nil
	return f
}

func (f *followingQuery) Test(n NodeNavigator) bool {
	return f.Predicate(n)
}

func (f *followingQuery) Clone() query {
	if f.Input == nil {
		return &followingQuery{Sibling: f.Sibling, Predicate: f.Predicate}
	}
	return &followingQuery{Input: f.Input.Clone(), Sibling: f.Sibling, Predicate: f.Predicate}
}

func (f *followingQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (f *followingQuery) Properties() queryProp {
	return queryProps.Merge
}

func (f *followingQuery) position() int {
	return f.posit
}

// contextSize returns the number of nodes the query selects on the
// following or following-sibling axis of the current context node.
func (f *followingQuery) contextSize() int {
	if f.context == nil {
		return 0
	}
	if f.size >= 0 {
		return f.size
	}
	f.size = 0
	node := f.context.Copy()
	if f.Sibling {
		for node.MoveToNext() {
			if f.Predicate(node) {
				f.size++
			}
		}
		return f.size
	}
	for {
		for !node.MoveToNext() {
			if !node.MoveToParent() {
				return f.size
			}
		}
		// Count node and its descendants.
		level := 0
		for {
			if f.Predicate(node) {
				f.size++
			}
			if node.MoveToChild() {
				level++
				continue
			}
			for level > 0 && !node.MoveToNext() {
				node.MoveToParent()
				level--
			}
			if level == 0 {
				break
			}
		}
	}
}

// precedingQuery is an XPath preceding node query.(preceding::*)
type precedingQuery struct {
	iterator  func() NodeNavigator
	posit     int
	table     map[uint64]bool
	context   NodeNavigator
	size      int
	Input     query
	Sibling   bool // The matching sibling node of current node.
	Predicate func(NodeNavigator) bool
}

func (p *precedingQuery) Select(t iterator) NodeNavigator {
	for {
		if p.iterator == nil {
			p.posit = 0
			node := p.Input.Select(t)
			if node == nil {
				return nil
			}
			node = node.Copy()
			p.context = node.Copy()
			p.size = -1
			if p.Sibling {
				p.iterator = func() NodeNavigator {
					for {
						for !node.MoveToPrevious() {
							return nil
						}
						if p.Predicate(node) {
							p.posit++
							return node
						}
					}
				}
			} else {
				// nodes holds the matching nodes of the current preceding
				// subtree in document order; they are returned from the end
				// so that the axis is walked in reverse document order.
				var nodes []NodeNavigator
				subtree := iteratorFunc(func() NodeNavigator { return node })
				p.iterator = func() NodeNavigator {
					for len(nodes) == 0 {
						for !node.MoveToPrevious() {
							if !node.MoveToParent() {
								return nil
							}
						}
						q := &descendantQuery{
							Self:      true,
							Input:     &contextQuery{},
							Predicate: p.Predicate,
						}
						for n := q.Select(subtree); n != nil; n = q.Select(subtree) {
							nodes = append(nodes, n.Copy())
						}
					}
					n := nodes[len(nodes)-1]
					nodes = nodes[:len(nodes)-1]
					p.posit++
					return n
				}
			}
		}
		for node := p.iterator(); node != nil; node = p.iterator() {
			if firstVisit(&p.table, node) {
				return node
			}
		}
		p.iterator = nil
	}
}

func (p *precedingQuery) Evaluate(t iterator) interface{} {
	p.Input.Evaluate(t)
	p.iterator = nil
	p.posit = 0
	p.table = nil
	return p
}

func (p *precedingQuery) Test(n NodeNavigator) bool {
	return p.Predicate(n)
}

func (p *precedingQuery) Clone() query {
	if p.Input == nil {
		return &precedingQuery{Sibling: p.Sibling, Predicate: p.Predicate}
	}
	return &precedingQuery{Input: p.Input.Clone(), Sibling: p.Sibling, Predicate: p.Predicate}
}

func (p *precedingQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (p *precedingQuery) Properties() queryProp {
	return queryProps.Merge | queryProps.Reverse
}

func (p *precedingQuery) position() int {
	return p.posit
}

// contextSize returns the number of nodes the query selects on the
// preceding or preceding-sibling axis of the current context node.
func (p *precedingQuery) contextSize() int {
	if p.context == nil {
		return 0
	}
	if p.size >= 0 {
		return p.size
	}
	p.size = 0
	node := p.context.Copy()
	if p.Sibling {
		for node.MoveToPrevious() {
			if p.Predicate(node) {
				p.size++
			}
		}
		return p.size
	}
	for {
		for !node.MoveToPrevious() {
			if !node.MoveToParent() {
				return p.size
			}
		}
		// Count node and its descendants.
		level := 0
		for {
			if p.Predicate(node) {
				p.size++
			}
			if node.MoveToChild() {
				level++
				continue
			}
			for level > 0 && !node.MoveToNext() {
				node.MoveToParent()
				level--
			}
			if level == 0 {
				break
			}
		}
	}
}

// parentQuery is an XPath parent node query.(parent::*)
type parentQuery struct {
	Input     query
	Predicate func(NodeNavigator) bool

	// table holds the parents already returned, so that siblings in the
	// input do not yield the same parent node more than once.
	table map[uint64]bool
}

func (p *parentQuery) Select(t iterator) NodeNavigator {
	for {
		node := p.Input.Select(t)
		if node == nil {
			return nil
		}
		node = node.Copy()
		if node.MoveToParent() && p.Predicate(node) {
			if !firstVisit(&p.table, node) {
				continue
			}
			return node
		}
	}
}

func (p *parentQuery) Evaluate(t iterator) interface{} {
	p.Input.Evaluate(t)
	// Reset the table when re-evaluating to ensure clean state
	p.table = nil
	return p
}

func (p *parentQuery) Clone() query {
	return &parentQuery{Input: p.Input.Clone(), Predicate: p.Predicate}
}

func (p *parentQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (p *parentQuery) Properties() queryProp {
	return queryProps.Position | queryProps.Count | queryProps.Cached | queryProps.Merge
}

func (p *parentQuery) Test(n NodeNavigator) bool {
	return p.Predicate(n)
}

// contextSize returns the number of nodes the query selects on the parent
// axis of the current context node. A context node has at most one parent,
// and a predicate is only evaluated for a parent that was selected.
func (p *parentQuery) contextSize() int {
	return 1
}

// selfQuery is an Self node query.(self::*)
type selfQuery struct {
	Input     query
	Predicate func(NodeNavigator) bool
}

func (s *selfQuery) Select(t iterator) NodeNavigator {
	for {
		node := s.Input.Select(t)
		if node == nil {
			return nil
		}

		if s.Predicate(node) {
			return node
		}
	}
}

func (s *selfQuery) Evaluate(t iterator) interface{} {
	s.Input.Evaluate(t)
	return s
}

func (s *selfQuery) Test(n NodeNavigator) bool {
	return s.Predicate(n)
}

// contextSize returns the number of nodes the query selects on the self
// axis of the current context node, which is only evaluated for a node that
// was selected.
func (s *selfQuery) contextSize() int {
	return 1
}

func (s *selfQuery) Clone() query {
	return &selfQuery{Input: s.Input.Clone(), Predicate: s.Predicate}
}

func (s *selfQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (s *selfQuery) Properties() queryProp {
	return queryProps.Merge
}

// filterQuery is an XPath query for predicate filter.
type filterQuery struct {
	Input      query
	Predicate  query
	Positional bool

	posit int
	ctx   NodeNavigator
}

// positionIterator is the iterator a positional predicate is evaluated with.
// When the predicate filters the result of an earlier predicate or of a
// parenthesized expression, valid is set and pos is the position of the
// current node within that node-set, which position() must report.
// input is the query the predicate filters, which last() asks for the
// context size.
type positionIterator struct {
	iterator
	pos   int
	valid bool
	input query
}

func (f *filterQuery) do(t iterator) bool {
	if f.Positional {
		t = positionIterator{iterator: t, pos: getNodePosition(f.Input), input: f.Input}
	}
	val := reflect.ValueOf(f.Predicate.Evaluate(t))
	switch val.Kind() {
	case reflect.Bool:
		return val.Bool()
	case reflect.String:
		return len(val.String()) > 0
	case reflect.Float64:
		pt := getNodePosition(f.Input)
		return val.Float() == float64(pt)
	default:
		if f.Predicate != nil {
			return f.Predicate.Select(t) != nil
		}
	}
	return false
}

func (f *filterQuery) position() int {
	return f.posit
}

func (f *filterQuery) Select(t iterator) NodeNavigator {
	// The predicate is evaluated with t.Current() moved to each node. Move it
	// back afterwards, so the other operands of an expression like
	// tag[@k] = @id are still evaluated against the original context node.
	if f.ctx == nil || !f.ctx.MoveTo(t.Current()) {
		f.ctx = t.Current().Copy()
	}
	for {

		node := f.Input.Select(t)
		if node == nil {
			return nil
		}
		node = node.Copy()

		t.Current().MoveTo(node)
		ok := f.do(t)
		t.Current().MoveTo(f.ctx)
		if ok {
			f.posit++
			return node
		}
	}
}

func (f *filterQuery) Evaluate(t iterator) interface{} {
	f.Input.Evaluate(t)
	// Reset the position when re-evaluating to ensure clean state
	f.posit = 0
	return f
}

func (f *filterQuery) Clone() query {
	return &filterQuery{Input: f.Input.Clone(), Predicate: f.Predicate.Clone(), Positional: f.Positional}
}

func (f *filterQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (f *filterQuery) Properties() queryProp {
	return (queryProps.Position | f.Input.Properties()) & (queryProps.Reverse | queryProps.Merge)
}

// functionQuery is an XPath function that returns a computed value for
// the Evaluate call of the current NodeNavigator node. Select call isn't
// applicable for functionQuery.
type functionQuery struct {
	Input query                             // Node Set
	Func  func(query, iterator) interface{} // The xpath function.
}

func (f *functionQuery) Select(t iterator) NodeNavigator {
	return nil
}

// Evaluate call a specified function that will returns the
// following value type: number,string,boolean.
func (f *functionQuery) Evaluate(t iterator) interface{} {
	return f.Func(f.Input, t)
}

func (f *functionQuery) Clone() query {
	if f.Input == nil {
		return &functionQuery{Func: f.Func}
	}
	return &functionQuery{Input: f.Input.Clone(), Func: f.Func}
}

func (f *functionQuery) ValueType() resultType {
	return xpathResultType.Any
}

func (f *functionQuery) Properties() queryProp {
	return queryProps.Merge
}

// transformFunctionQuery diffs from functionQuery where the latter computes a scalar
// value (number,string,boolean) for the current NodeNavigator node while the former
// (transformFunctionQuery) performs a mapping or transform of the current NodeNavigator
// and returns a new NodeNavigator. It is used for non-scalar XPath functions such as
// reverse(), remove(), subsequence(), unordered(), etc.
type transformFunctionQuery struct {
	Input    query
	Func     func(query, iterator) func() NodeNavigator
	iterator func() NodeNavigator
}

func (f *transformFunctionQuery) Select(t iterator) NodeNavigator {
	if f.iterator == nil {
		f.iterator = f.Func(f.Input, t)
	}
	return f.iterator()
}

func (f *transformFunctionQuery) Evaluate(t iterator) interface{} {
	f.Input.Evaluate(t)
	f.iterator = nil
	return f
}

func (f *transformFunctionQuery) Clone() query {
	return &transformFunctionQuery{Input: f.Input.Clone(), Func: f.Func}
}

func (f *transformFunctionQuery) ValueType() resultType {
	return xpathResultType.Any
}

func (f *transformFunctionQuery) Properties() queryProp {
	return queryProps.Merge
}

// constantQuery is an XPath constant operand.
type constantQuery struct {
	Val interface{}
}

func (c *constantQuery) Select(t iterator) NodeNavigator {
	return nil
}

func (c *constantQuery) Evaluate(t iterator) interface{} {
	return c.Val
}

func (c *constantQuery) Clone() query {
	return c
}

func (c *constantQuery) ValueType() resultType {
	return getXPathType(c.Val)
}

func (c *constantQuery) Properties() queryProp {
	return queryProps.Position | queryProps.Count | queryProps.Cached | queryProps.Merge
}

type groupQuery struct {
	posit int
	// buffer holds the nodes of a reverse-axis Input in document order.
	buffer []NodeNavigator
	read   bool

	Input query
}

func (g *groupQuery) Select(t iterator) NodeNavigator {
	var node NodeNavigator
	if g.Input.Properties()&queryProps.Reverse != 0 {
		// A predicate on the group counts positions in document order
		// (XPath 1.0 section 3.3), so read the whole reverse axis first.
		if !g.read {
			for n := g.Input.Select(t); n != nil; n = g.Input.Select(t) {
				g.buffer = append(g.buffer, n.Copy())
			}
			g.buffer = sortAndDedupNodes(g.buffer)
			g.read = true
		}
		if g.posit < len(g.buffer) {
			node = g.buffer[g.posit]
		}
	} else {
		node = g.Input.Select(t)
	}
	if node == nil {
		return nil
	}
	g.posit++
	return node
}

func (g *groupQuery) Evaluate(t iterator) interface{} {
	g.posit = 0
	g.buffer, g.read = nil, false
	return g.Input.Evaluate(t)
}

func (g *groupQuery) Clone() query {
	return &groupQuery{Input: g.Input.Clone()}
}

func (g *groupQuery) ValueType() resultType {
	return g.Input.ValueType()
}

func (g *groupQuery) Properties() queryProp {
	return queryProps.Position
}

func (g *groupQuery) position() int {
	return g.posit
}

// logicalQuery is an XPath logical expression.
type logicalQuery struct {
	Left, Right query

	Do func(iterator, interface{}, interface{}) interface{}
}

func (l *logicalQuery) Select(t iterator) NodeNavigator {
	return nil
}

func (l *logicalQuery) Evaluate(t iterator) interface{} {
	m := l.Left.Evaluate(t)
	n := l.Right.Evaluate(t)
	return l.Do(t, m, n)
}

func (l *logicalQuery) Clone() query {
	return &logicalQuery{Left: l.Left.Clone(), Right: l.Right.Clone(), Do: l.Do}
}

func (l *logicalQuery) ValueType() resultType {
	return xpathResultType.Boolean
}

func (l *logicalQuery) Properties() queryProp {
	return queryProps.Merge
}

// numericQuery is an XPath numeric operator expression.
type numericQuery struct {
	Left, Right query

	Do func(iterator, interface{}, interface{}) interface{}
}

func (n *numericQuery) Select(t iterator) NodeNavigator {
	return nil
}

func (n *numericQuery) Evaluate(t iterator) interface{} {
	// Snapshot the operator's context so each operand evaluates and coerces
	// against equivalent context. filterQuery (predicates) mutates t.Current()
	// while selecting the left operand; without restore, a context-sensitive
	// right operand (e.g. count(self::*)) observes the moved navigator.
	// Eager asNumber materializes node-set coercion before restore so Do's
	// lazy conversion cannot re-Select against the wrong context either.
	root := t.Current().Copy()
	m := asNumber(t, n.Left.Evaluate(t))
	t.Current().MoveTo(root)
	k := asNumber(t, n.Right.Evaluate(t))
	t.Current().MoveTo(root)
	return n.Do(t, m, k)
}

func (n *numericQuery) Clone() query {
	return &numericQuery{Left: n.Left.Clone(), Right: n.Right.Clone(), Do: n.Do}
}

func (n *numericQuery) ValueType() resultType {
	return xpathResultType.Number
}

func (n *numericQuery) Properties() queryProp {
	return queryProps.Merge
}

type booleanQuery struct {
	IsOr        bool
	Left, Right query
	iterator    func() NodeNavigator
}

func (b *booleanQuery) Select(t iterator) NodeNavigator {
	if b.iterator == nil {
		var list []NodeNavigator
		i := 0
		root := t.Current().Copy()
		if b.IsOr {
			for {
				node := b.Left.Select(t)
				if node == nil {
					break
				}
				node = node.Copy()
				list = append(list, node)
			}
			t.Current().MoveTo(root)
			for {
				node := b.Right.Select(t)
				if node == nil {
					break
				}
				node = node.Copy()
				list = append(list, node)
			}
		} else {
			var m []NodeNavigator
			var n []NodeNavigator
			for {
				node := b.Left.Select(t)
				if node == nil {
					break
				}
				node = node.Copy()
				list = append(m, node)
			}
			t.Current().MoveTo(root)
			for {
				node := b.Right.Select(t)
				if node == nil {
					break
				}
				node = node.Copy()
				list = append(n, node)
			}
			for _, k := range m {
				for _, j := range n {
					if nodeID(k) == nodeID(j) {
						list = append(list, k)
					}
				}
			}
		}

		b.iterator = func() NodeNavigator {
			if i >= len(list) {
				return nil
			}
			node := list[i]
			i++
			return node
		}
	}
	return b.iterator()
}

func (b *booleanQuery) Evaluate(t iterator) interface{} {
	n := t.Current().Copy()

	m := b.Left.Evaluate(t)
	left := asBool(t, m)
	if b.IsOr && left {
		return true
	} else if !b.IsOr && !left {
		return false
	}

	t.Current().MoveTo(n)
	m = b.Right.Evaluate(t)
	return asBool(t, m)
}

func (b *booleanQuery) Clone() query {
	return &booleanQuery{IsOr: b.IsOr, Left: b.Left.Clone(), Right: b.Right.Clone()}
}

func (b *booleanQuery) ValueType() resultType {
	return xpathResultType.Boolean
}

func (b *booleanQuery) Properties() queryProp {
	return queryProps.Merge
}

type unionQuery struct {
	Left, Right query
	iterator    func() NodeNavigator
}

func (u *unionQuery) Select(t iterator) NodeNavigator {
	if u.iterator == nil {
		var list []NodeNavigator
		root := t.Current().Copy()
		for {
			node := u.Left.Select(t)
			if node == nil {
				break
			}
			list = append(list, node.Copy())

		}
		t.Current().MoveTo(root)
		for {
			node := u.Right.Select(t)
			if node == nil {
				break
			}
			list = append(list, node.Copy())
		}
		// A union is a node-set; return it in document order. If only one
		// operand selected nodes, keep that operand's order unchanged.
		if len(list) > 1 {
			list = sortAndDedupNodes(list)
		}
		var i int
		u.iterator = func() NodeNavigator {
			if i >= len(list) {
				return nil
			}
			node := list[i]
			i++
			return node
		}
	}
	return u.iterator()
}

func (u *unionQuery) Evaluate(t iterator) interface{} {
	u.iterator = nil
	u.Left.Evaluate(t)
	u.Right.Evaluate(t)
	return u
}

func (u *unionQuery) Clone() query {
	return &unionQuery{Left: u.Left.Clone(), Right: u.Right.Clone()}
}

func (u *unionQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (u *unionQuery) Properties() queryProp {
	return queryProps.Merge
}

// bufferedQuery reads every node of Input before returning the first one,
// so that last() in the predicate that filters it can ask for the context
// size. Evaluate starts a new node-set, as a mergeQuery does for each
// context node.
type bufferedQuery struct {
	buffer []NodeNavigator
	read   bool
	posit  int

	Input query
}

func (q *bufferedQuery) fill(t iterator) {
	if q.read {
		return
	}
	for node := q.Input.Select(t); node != nil; node = q.Input.Select(t) {
		q.buffer = append(q.buffer, node.Copy())
	}
	q.read = true
}

func (q *bufferedQuery) Select(t iterator) NodeNavigator {
	q.fill(t)
	if q.posit >= len(q.buffer) {
		return nil
	}
	q.posit++
	return q.buffer[q.posit-1]
}

func (q *bufferedQuery) Evaluate(t iterator) interface{} {
	q.Input.Evaluate(t)
	q.buffer, q.read, q.posit = nil, false, 0
	return q
}

func (q *bufferedQuery) Clone() query {
	return &bufferedQuery{Input: q.Input.Clone()}
}

func (q *bufferedQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (q *bufferedQuery) Properties() queryProp {
	return q.Input.Properties()
}

func (q *bufferedQuery) position() int {
	return q.posit
}

func (q *bufferedQuery) contextSize() int {
	return len(q.buffer)
}

type descendantOverDescendantQuery struct {
	name        string
	level       int
	posit       int
	currentNode NodeNavigator
	table       map[uint64]bool

	Input     query
	MatchSelf bool
	Predicate func(NodeNavigator) bool
}

func (d *descendantOverDescendantQuery) moveToFirstChild() bool {
	if d.currentNode.MoveToChild() {
		d.level++
		return true
	}
	return false
}

func (d *descendantOverDescendantQuery) moveUpUntilNext() bool {
	for !d.currentNode.MoveToNext() {
		d.level--
		if d.level == 0 {
			return false
		}
		d.currentNode.MoveToParent()
	}
	return true
}

func (d *descendantOverDescendantQuery) Select(t iterator) NodeNavigator {
	for {
		if d.level == 0 {
			node := d.Input.Select(t)
			if node == nil {
				return nil
			}
			d.currentNode = node.Copy()
			d.posit = 0
			if d.MatchSelf && d.Predicate(d.currentNode) && firstVisit(&d.table, d.currentNode) {
				d.posit = 1
				return d.currentNode
			}
			// The input node itself is not on the descendant axis. Without
			// a child there is nothing to select for it.
			if !d.moveToFirstChild() {
				continue
			}
		} else if !d.moveUpUntilNext() {
			continue
		}
		for ok := true; ok; ok = d.moveToFirstChild() {
			if d.Predicate(d.currentNode) && firstVisit(&d.table, d.currentNode) {
				d.posit++
				return d.currentNode
			}
		}
	}
}

func (d *descendantOverDescendantQuery) Evaluate(t iterator) interface{} {
	d.Input.Evaluate(t)
	d.table = nil
	return d
}

func (d *descendantOverDescendantQuery) Clone() query {
	return &descendantOverDescendantQuery{Input: d.Input.Clone(), Predicate: d.Predicate, MatchSelf: d.MatchSelf}
}

func (d *descendantOverDescendantQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (d *descendantOverDescendantQuery) Properties() queryProp {
	return queryProps.Merge
}

func (d *descendantOverDescendantQuery) position() int {
	return d.posit
}

type mergeQuery struct {
	Input query
	Child query

	iterator func() NodeNavigator
}

func (m *mergeQuery) Select(t iterator) NodeNavigator {
	if m.iterator == nil {
		var list []NodeNavigator
		// The child step is selected with t.Current() moved to each input
		// node. Move it back to the context node before the next input node
		// and at the end, so that in p[q/a[1] = @id] the @id is evaluated
		// against p and not against the last q.
		ctx := t.Current().Copy()
		for {
			root := m.Input.Select(t)
			if root == nil {
				break
			}
			m.Child.Evaluate(t)
			root = root.Copy()
			t.Current().MoveTo(root)
			for node := m.Child.Select(t); node != nil; node = m.Child.Select(t) {
				list = append(list, node.Copy())
			}
			t.Current().MoveTo(ctx)
		}

		if len(list) > 1 {
			list = sortAndDedupNodes(list)
		}

		i := 0
		m.iterator = func() NodeNavigator {
			if i >= len(list) {
				return nil
			}
			result := list[i]
			i++
			return result
		}
	}
	return m.iterator()
}

func (m *mergeQuery) Evaluate(t iterator) interface{} {
	m.Input.Evaluate(t)
	m.iterator = nil
	return m
}

func (m *mergeQuery) Clone() query {
	return &mergeQuery{Input: m.Input.Clone(), Child: m.Child.Clone()}
}

func (m *mergeQuery) ValueType() resultType {
	return xpathResultType.NodeSet
}

func (m *mergeQuery) Properties() queryProp {
	return queryProps.Position | queryProps.Count | queryProps.Cached | queryProps.Merge
}

// firstVisit records n in table and reports whether it was not there yet.
// An input axis can overlap across different context nodes (e.g. //div//a with
// nested div elements), and a node-set must not contain a node twice.
func firstVisit(table *map[uint64]bool, n NodeNavigator) bool {
	if *table == nil {
		*table = make(map[uint64]bool)
	}
	id := nodeID(n)
	if (*table)[id] {
		return false
	}
	(*table)[id] = true
	return true
}

// https://github.com/antchfx/xpath/issues/185
func nodeID(n NodeNavigator) uint64 {
	if p, ok := n.(NodeIdentity); ok {
		return p.Identity()
	}
	// Fallback for implementations that do not implement NodeIdentity.
	return getHashCode(n)
}

var hashBufferPool = sync.Pool{
	New: func() interface{} {
		return &bytes.Buffer{}
	},
}

func getHashCode(n NodeNavigator) uint64 {
	n = n.Copy()
	buf := hashBufferPool.Get().(*bytes.Buffer)
	defer func() {
		buf.Reset()
		hashBufferPool.Put(buf)
	}()
	writeString := func(s string) {
		var l [4]byte
		binary.LittleEndian.PutUint32(l[:], uint32(len(s)))
		buf.Write(l[:])
		buf.WriteString(s)
	}
	writeUint32 := func(v uint32) {
		var l [4]byte
		binary.LittleEndian.PutUint32(l[:], v)
		buf.Write(l[:])
	}

	switch n.NodeType() {
	case AttributeNode, TextNode, CommentNode:
		buf.WriteByte(byte(n.NodeType()))
		writeString(n.LocalName())
		writeString(n.Value())
		// https://github.com/antchfx/htmlquery/issues/25
		d := uint32(1)
		for n.MoveToPrevious() {
			d++
		}
		writeUint32(d)
		for n.MoveToParent() {
			d = 1
			for n.MoveToPrevious() {
				d++
			}
			writeUint32(d)
		}
	case ElementNode:
		writeString(n.Prefix())
		writeString(n.LocalName())

		d := uint32(1)
		for n.MoveToPrevious() {
			d++
		}
		writeUint32(d)

		for n.MoveToParent() {
			d = 1
			for n.MoveToPrevious() {
				d++
			}
			writeUint32(d)
		}
	}

	h := fnv.New64a()
	h.Write(buf.Bytes())
	return h.Sum64()
}

// getNodeOrderKey returns the sibling index of each ancestor of n from
// the root down to n. An attribute gets an extra -1 so that it sorts after
// its element and before the element's children.
func getNodeOrderKey(n NodeNavigator) []int {
	var key []int
	if n.NodeType() == AttributeNode {
		key = append(key, -1)
		n.MoveToParent()
	}
	for {
		d := 0
		for n.MoveToPrevious() {
			d++
		}
		key = append(key, d)
		if !n.MoveToParent() {
			break
		}
	}
	for i, j := 0, len(key)-1; i < j; i, j = i+1, j-1 {
		key[i], key[j] = key[j], key[i]
	}
	return key
}

// firstNodeInDocumentOrder applies the XPath scalar-conversion rule without
// changing the order q selects nodes in. If q selects them in document order,
// the first one is enough; otherwise every selected node is considered.
func firstNodeInDocumentOrder(t iterator, q query) NodeNavigator {
	first := q.Select(t)
	if first == nil || selectionOrder(q) != orderNone {
		return first
	}
	first = first.Copy()
	key := getNodeOrderKey(first.Copy())
	depth := depthBelowOrdered(q)
	for node := q.Select(t); node != nil; node = q.Select(t) {
		k := getNodeOrderKey(node.Copy())
		if orderKeyLess(k, key) {
			first, key = node.Copy(), k
		} else if depth > 0 && orderKeyLess(key, k[:len(k)-depth]) {
			// The ancestor this node was reached from is after first, and so
			// are all the following ones.
			break
		}
	}
	return first
}

// depthBelowOrdered returns how many levels the nodes q selects are below the
// nodes of a query in document order that they are reached from by child and
// attribute steps, or 0 if there is no such query.
func depthBelowOrdered(q query) int {
	var input query
	switch q := q.(type) {
	case *selfQuery:
		return depthBelowOrdered(q.Input)
	case *filterQuery:
		return depthBelowOrdered(q.Input)
	case *bufferedQuery:
		return depthBelowOrdered(q.Input)
	case *groupQuery:
		return depthBelowOrdered(q.Input)
	case *childQuery:
		input = q.Input
	case *cachedChildQuery:
		input = q.Input
	case *attributeQuery:
		input = q.Input
	default:
		return 0
	}
	if selectionOrder(input) >= orderDocument {
		return 1
	}
	if depth := depthBelowOrdered(input); depth > 0 {
		return depth + 1
	}
	return 0
}

// nodeOrder is what is known about the nodes a query selects, from the
// weakest to the strongest guarantee. Each one includes those before it.
type nodeOrder int

const (
	orderNone     nodeOrder = iota // no known order
	orderDocument                  // document order
	orderLevel                     // and all nodes have the same depth
	orderSingle                    // and there is at most one node
)

// selectionOrder returns the order q selects its nodes in. A step that is
// applied to several input nodes returns their results one input node after
// another, which is document order only if those results can't interleave.
func selectionOrder(q query) nodeOrder {
	switch q := q.(type) {
	case *contextQuery, *absoluteQuery:
		return orderSingle
	case *selfQuery:
		return selectionOrder(q.Input)
	case *filterQuery:
		return selectionOrder(q.Input)
	case *bufferedQuery:
		return selectionOrder(q.Input)
	case *groupQuery:
		return selectionOrder(q.Input)
	case *childQuery:
		return childOrder(q.Input)
	case *cachedChildQuery:
		return childOrder(q.Input)
	case *parentQuery:
		// Nodes of different depths can have their parents in any order.
		if order := selectionOrder(q.Input); order >= orderLevel {
			return order
		}
		return orderNone
	case *attributeQuery:
		return descendantOrder(q.Input)
	case *descendantQuery:
		return descendantOrder(q.Input)
	case *descendantOverDescendantQuery:
		return descendantOrder(q.Input)
	case *followingQuery:
		if selectionOrder(q.Input) == orderSingle {
			return orderDocument
		}
		return orderNone
	case *ancestorQuery, *precedingQuery:
		return orderNone
	}
	// mergeQuery and unionQuery sort their nodes. The nodes of a function such
	// as reverse() are a sequence, which keeps its own order.
	return orderDocument
}

// childOrder returns the order of the children of the nodes input selects. An
// input node inside another one can have children before those of the outer.
func childOrder(input query) nodeOrder {
	if selectionOrder(input) >= orderLevel {
		return orderLevel
	}
	return orderNone
}

// descendantOrder returns the order of the attributes or the descendants of
// the nodes input selects. Unlike children, they stay in document order when
// one input node is inside another, because a node is selected only once.
func descendantOrder(input query) nodeOrder {
	if selectionOrder(input) >= orderDocument {
		return orderDocument
	}
	return orderNone
}

// sortAndDedupNodes sorts nodes in document order and removes duplicates
// in a single pass, without using a hash map.
func sortAndDedupNodes(nodes []NodeNavigator) []NodeNavigator {
	n := len(nodes)
	if n <= 1 {
		return nodes
	}

	keys := make([][]int, n)
	for i, node := range nodes {
		keys[i] = getNodeOrderKey(node.Copy())
	}
	sort.Stable(nodesByOrder{nodes, keys})
	var table map[uint64]bool
	w := 0
	for i := 0; i < n; i++ {
		if !firstVisit(&table, nodes[i]) {
			continue
		}
		if w != i {
			nodes[w] = nodes[i]
		}
		w++
	}
	return nodes[:w]
}

type nodesByOrder struct {
	nodes []NodeNavigator
	keys  [][]int
}

func (s nodesByOrder) Len() int { return len(s.nodes) }

func (s nodesByOrder) Swap(i, j int) {
	s.nodes[i], s.nodes[j] = s.nodes[j], s.nodes[i]
	s.keys[i], s.keys[j] = s.keys[j], s.keys[i]
}

func (s nodesByOrder) Less(i, j int) bool {
	return orderKeyLess(s.keys[i], s.keys[j])
}

// orderKeyLess reports whether the node with the order key a is before the
// node with the order key b in document order.
func orderKeyLess(a, b []int) bool {
	for k := 0; k < len(a) && k < len(b); k++ {
		if a[k] != b[k] {
			return a[k] < b[k]
		}
	}
	return len(a) < len(b)
}

func getNodePosition(q query) int {
	type Position interface {
		position() int
	}
	if count, ok := q.(Position); ok {
		return count.position()
	}
	return 1
}

// getContextSize returns the number of nodes the query q selects for its
// current context node, which is the context size last() returns, and
// whether q can count them.
func getContextSize(q query) (int, bool) {
	type contextSize interface {
		contextSize() int
	}
	if s, ok := q.(contextSize); ok {
		return s.contextSize(), true
	}
	return 0, false
}

func getXPathType(i interface{}) resultType {
	v := reflect.ValueOf(i)
	switch v.Kind() {
	case reflect.Float64:
		return xpathResultType.Number
	case reflect.String:
		return xpathResultType.String
	case reflect.Bool:
		return xpathResultType.Boolean
	default:
		if _, ok := i.(query); ok {
			return xpathResultType.NodeSet
		}
	}
	panic(fmt.Errorf("xpath unknown value type: %v", v.Kind()))
}
