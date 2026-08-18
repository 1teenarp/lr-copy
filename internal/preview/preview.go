// Package preview renders the planned import as an indented tree of
// destination directories, showing how many files would be added to each
// subtree, broken down by operation (new / replaced / skipped).
package preview

import (
	"fmt"
	"sort"
	"strings"
)

// Status is the operation a planned file would perform against its
// destination (whether it already exists).
type Status int

const (
	// StatusNew means the destination does not exist yet.
	StatusNew Status = iota
	// StatusReplaced means the destination exists and would be overwritten.
	StatusReplaced
	// StatusSkipped means the destination exists and would be left untouched.
	StatusSkipped
)

// File is a planned destination file, relative to the import base directory.
type File struct {
	Rel    string // path relative to base, no leading slash
	Status Status
}

// Counts aggregates operations across a directory subtree.
type Counts struct {
	New      int
	Replaced int
	Skipped  int
}

// Added is the number of files that would be written to the subtree.
func (c Counts) Added() int { return c.New + c.Replaced }

// Total is the total number of planned files in the subtree.
func (c Counts) Total() int { return c.New + c.Replaced + c.Skipped }

func (c Counts) add(s Status, n int) Counts {
	switch s {
	case StatusReplaced:
		c.Replaced += n
	case StatusSkipped:
		c.Skipped += n
	default:
		c.New += n
	}
	return c
}

type node struct {
	name     string
	children map[string]*node
	own      Counts // files directly in this directory
	counts   Counts // own + all descendants (per-subtree)
}

func newNode(name string) *node {
	return &node{name: name, children: map[string]*node{}}
}

// buildTree folds each file's directory path into the tree and aggregates
// counts so every node reports its whole subtree.
func buildTree(files []File) *node {
	root := newNode(".")
	for _, f := range files {
		parts := strings.Split(f.Rel, "/")
		cur := root
		// descend into all but the final component (the filename)
		for _, p := range parts[:len(parts)-1] {
			if p == "" {
				continue
			}
			child, ok := cur.children[p]
			if !ok {
				child = newNode(p)
				cur.children[p] = child
			}
			cur = child
		}
		cur.own = cur.own.add(f.Status, 1)
	}
	aggregate(root)
	return root
}

// aggregate computes each node's subtree counts in post-order.
func aggregate(n *node) Counts {
	total := n.own
	for _, c := range n.children {
		cc := aggregate(c)
		total = total.addFrom(cc)
	}
	n.counts = total
	return total
}

func (c Counts) addFrom(o Counts) Counts {
	c.New += o.New
	c.Replaced += o.Replaced
	c.Skipped += o.Skipped
	return c
}

// Render produces the tree for the planned files under base.
func Render(base string, files []File) string {
	var b strings.Builder
	fmt.Fprintf(&b, "destination: %s\n", base)

	var walk func(n *node, depth int)
	walk = func(n *node, depth int) {
		keys := make([]string, 0, len(n.children))
		for k := range n.children {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			c := n.children[k]
			indent := strings.Repeat("    ", depth)
			if c.counts.Total() > 0 {
				fmt.Fprintf(&b, "%s└── %s/  %s\n", indent, k, formatCounts(c.counts))
			}
			walk(c, depth+1)
		}
	}
	walk(buildTree(files), 0)
	return b.String()
}

// formatCounts renders e.g. "3 files: +2 added (1 new, 1 replaced), 1 skipped".
func formatCounts(c Counts) string {
	return fmt.Sprintf("(%d files: +%d added (%d new, %d replaced), %d skipped)",
		c.Total(), c.Added(), c.New, c.Replaced, c.Skipped)
}
