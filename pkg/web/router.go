package web

import (
	"net/http"
	"strings"
)

// router 负责路由的注册、查找与请求分发。
type router struct {
	roots    map[string]*node       // 按 HTTP 方法区分的前缀树根节点
	handlers map[string]HandlerFunc // key = method + "-" + pattern
}

func newRouter() *router {
	return &router{
		roots:    make(map[string]*node),
		handlers: make(map[string]HandlerFunc),
	}
}

// parsePattern 把路由模式按 "/" 切分成路径片段，忽略空片段。
// 遇到 * 通配符即停止——它必须位于末尾，并匹配剩余所有路径。
func parsePattern(pattern string) []string {
	vs := strings.Split(pattern, "/")
	parts := make([]string, 0, len(vs))
	for _, item := range vs {
		if item == "" {
			continue
		}
		parts = append(parts, item)
		if item[0] == '*' {
			break
		}
	}
	return parts
}

// addRoute 注册一条路由：把 pattern 插入对应方法的前缀树，并保存 handler。
func (r *router) addRoute(method, pattern string, handler HandlerFunc) {
	parts := parsePattern(pattern)
	key := method + "-" + pattern

	root, ok := r.roots[method]
	if !ok {
		root = &node{}
		r.roots[method] = root
	}
	root.insert(pattern, parts, 0)
	r.handlers[key] = handler
}

// getRoute 查找 method + path 命中的路由节点，并提取动态参数。
func (r *router) getRoute(method, path string) (*node, map[string]string) {
	searchParts := parsePattern(path)
	params := make(map[string]string)

	root, ok := r.roots[method]
	if !ok {
		return nil, nil
	}

	n := root.search(searchParts, 0)
	if n == nil {
		return nil, nil
	}

	// 用命中节点的完整 pattern 与请求路径逐段对齐，提取 : 与 * 参数
	parts := parsePattern(n.pattern)
	for i, part := range parts {
		switch {
		case part[0] == ':':
			if i < len(searchParts) {
				params[part[1:]] = searchParts[i]
			}
		case part[0] == '*' && len(part) > 1:
			params[part[1:]] = strings.Join(searchParts[i:], "/")
		}
	}
	return n, params
}

// handle 分发请求：命中路由则追加路由 handler，否则追加 404 handler，
// 最后调用 c.Next() 驱动整条中间件责任链。
func (r *router) handle(c *Context) {
	n, params := r.getRoute(c.Method, c.Path)
	if n != nil {
		c.Params = params
		key := c.Method + "-" + n.pattern
		c.handlers = append(c.handlers, r.handlers[key])
	} else {
		c.handlers = append(c.handlers, func(c *Context) {
			c.String(http.StatusNotFound, "404 NOT FOUND: %s", c.Path)
		})
	}
	c.Next()
}
