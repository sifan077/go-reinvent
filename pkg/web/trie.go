package web

import "strings"

// node 是路由前缀树中的节点。
// 每个节点代表 URL 路径中的一个片段（part），整条路径构成一棵树。
type node struct {
	pattern  string  // 完整路由模式，仅路由终点节点非空，如 /user/:id
	part     string  // 当前节点对应的路径片段，如 user / :id / *filepath
	children []*node // 子节点
	isWild   bool    // 是否为通配节点（part 以 : 或 * 开头）
}

// matchChild 返回 part 完全相等的子节点，用于「插入」路由。
//
// 踩坑：gee 原实现这里用 `child.part == part || child.isWild`，
// 若先注册 /user/:id 再注册 /user/list，插入 list 时会误复用 :id 通配节点，
// 导致静态路由挂到通配节点下、永远无法直接命中。
// 因此插入时只做精确匹配：静态、:id、*filepath 各自成为独立节点。
func (n *node) matchChild(part string) *node {
	for _, child := range n.children {
		if child.part == part {
			return child
		}
	}
	return nil
}

// matchChildren 返回所有匹配 part 的子节点，用于「查找」路由。
// 查找不能只取第一个匹配，因为同一层可能既有静态节点又有通配节点。
// 静态精确匹配排在前面，保证 /user/list 优先于 /user/:id 命中（与注册顺序无关）。
func (n *node) matchChildren(part string) []*node {
	nodes := make([]*node, 0)
	for _, child := range n.children {
		if child.part == part {
			nodes = append(nodes, child)
		}
	}
	for _, child := range n.children {
		if child.isWild {
			nodes = append(nodes, child)
		}
	}
	return nodes
}

// insert 将 pattern 对应的路径片段插入到前缀树中。
func (n *node) insert(pattern string, parts []string, height int) {
	// 路径片段已全部插入，当前节点即为该路由的终点，记录完整 pattern
	if len(parts) == height {
		n.pattern = pattern
		return
	}

	part := parts[height]
	child := n.matchChild(part)
	if child == nil {
		child = &node{part: part, isWild: part[0] == ':' || part[0] == '*'}
		n.children = append(n.children, child)
	}
	child.insert(pattern, parts, height+1)
}

// search 在前缀树中查找 parts 对应的路由终点节点。
func (n *node) search(parts []string, height int) *node {
	// 路径已走完，或遇到 * 通配节点（可匹配剩余所有片段）
	if len(parts) == height || strings.HasPrefix(n.part, "*") {
		if n.pattern == "" {
			return nil // 不是路由终点
		}
		return n
	}

	part := parts[height]
	children := n.matchChildren(part)
	for _, child := range children {
		if result := child.search(parts, height+1); result != nil {
			return result
		}
	}
	return nil
}
