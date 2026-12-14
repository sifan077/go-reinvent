// Package web 是一个基于 net/http 的轻量 Web 框架：自研前缀树路由、中间件链和路由分组。
package web

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
)

// HandlerFunc 是框架的请求处理函数签名。
type HandlerFunc func(*Context)

// RouterGroup 描述一个路由分组：分组前缀、分组中间件及其归属的 Engine。
// 所有分组共享同一个 Engine 实例，分组之间可以嵌套。
type RouterGroup struct {
	prefix      string
	middlewares []HandlerFunc
	parent      *RouterGroup
	engine      *Engine
}

// Engine 是框架核心，实现 http.Handler 接口。
// 它嵌入根 RouterGroup，因此可直接调用 GET/POST/Use 等方法。
type Engine struct {
	*RouterGroup
	router *router
	groups []*RouterGroup // 保存所有分组，用于按请求路径收集中间件
	cfg    config

	mu     sync.Mutex
	server *http.Server // Run 启动后保存，供 Shutdown 优雅关闭
}

// New 创建 Web 引擎。
func New(opts ...Option) *Engine {
	engine := &Engine{
		router: newRouter(),
		cfg:    applyOptions(opts),
	}
	engine.RouterGroup = &RouterGroup{engine: engine}
	engine.groups = []*RouterGroup{engine.RouterGroup}
	return engine
}

// Group 创建一个新的路由分组，前缀相对父分组累加。
func (group *RouterGroup) Group(prefix string) *RouterGroup {
	engine := group.engine
	newGroup := &RouterGroup{
		prefix: group.prefix + prefix,
		parent: group,
		engine: engine,
	}
	engine.groups = append(engine.groups, newGroup)
	return newGroup
}

// Use 为分组添加中间件，作用于该分组及其子分组下的路由。
func (group *RouterGroup) Use(middlewares ...HandlerFunc) {
	group.middlewares = append(group.middlewares, middlewares...)
}

// addRoute 注册路由到分组对应前缀下。
func (group *RouterGroup) addRoute(method, comp string, handler HandlerFunc) {
	pattern := group.prefix + comp
	log.Printf("web: route %-6s %s", method, pattern)
	group.engine.router.addRoute(method, pattern, handler)
}

// Handle 注册任意 HTTP 方法的路由。
func (group *RouterGroup) Handle(method, pattern string, handler HandlerFunc) {
	group.addRoute(method, pattern, handler)
}

// GET 注册 GET 路由。
func (group *RouterGroup) GET(pattern string, handler HandlerFunc) {
	group.addRoute(http.MethodGet, pattern, handler)
}

// POST 注册 POST 路由。
func (group *RouterGroup) POST(pattern string, handler HandlerFunc) {
	group.addRoute(http.MethodPost, pattern, handler)
}

// ServeHTTP 实现 http.Handler：收集匹配的分组中间件，然后交给 router 分发。
func (e *Engine) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	var middlewares []HandlerFunc
	for _, group := range e.groups {
		if matchGroupPrefix(group.prefix, req.URL.Path) {
			middlewares = append(middlewares, group.middlewares...)
		}
	}

	c := newContext(w, req)
	c.handlers = middlewares
	e.router.handle(c)
}

// matchGroupPrefix 判断请求路径是否落在分组前缀下。
//
// 踩坑：gee 原实现用 strings.HasPrefix(path, group.prefix)，
// 会把 /v10 误判为属于 /v1 分组。这里要求「完全相等或以 prefix+/ 开头」，
// 保证分组边界准确，同时根分组的空 prefix 始终匹配。
func matchGroupPrefix(prefix, path string) bool {
	if prefix == "" {
		return true
	}
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// Server 返回一个按 Option 配置好的 http.Server，Handler 为本引擎。
// 便于外部自行控制监听与关闭。
func (e *Engine) Server(addr string) *http.Server {
	return &http.Server{
		Addr:         addr,
		Handler:      e,
		ReadTimeout:  e.cfg.readTimeout,
		WriteTimeout: e.cfg.writeTimeout,
		IdleTimeout:  e.cfg.idleTimeout,
	}
}

// Run 启动 HTTP 服务（阻塞），直到服务关闭或发生错误。
func (e *Engine) Run(addr string) error {
	srv := e.Server(addr)
	e.mu.Lock()
	e.server = srv
	e.mu.Unlock()
	return srv.ListenAndServe()
}

// Shutdown 优雅关闭 Run 启动的服务：停止接收新请求并等待在途请求完成。
// 若服务尚未启动，直接返回 nil。
func (e *Engine) Shutdown(ctx context.Context) error {
	e.mu.Lock()
	srv := e.server
	e.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}
