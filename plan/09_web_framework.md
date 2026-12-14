# 简易 Web 框架 · 设计规划

## Context

go-reinvent 项目路线图第 8 个模块（学习路线中的「简易 Web 框架」）。参考 gee（geektutu 的 Web 框架）从零实现：基于标准库 `net/http` 自研前缀树路由、中间件链和路由分组。从 MVP 出发，分阶段构建一个轻量、零依赖、可优雅关闭的 HTTP Server 封装。

设计目标：
- 零第三方依赖，核心逻辑（路由匹配、中间件调度）自己写
- 兼容标准库：`Engine` 实现 `http.Handler`，可直接交给 `http.Server`
- 用项目统一的 Option 模式做服务配置

---

## 阶段一：MVP — Engine + 静态路由

### 目标

实现一个能跑起来的最小 Web 服务：注册静态路由、监听端口、返回响应。

### 核心思路

```
Engine 是框架核心：
  - 内嵌 http.Handler 接口（ServeHTTP），负责请求分发
  - 提供 GET/POST 方法注册路由
  - Run(addr) 内部调用 http.ListenAndServe 启动服务

HandlerFunc：
  - 统一的函数签名 func(*Context)，屏蔽 net/http 的原始签名
  - 区别于 func(http.ResponseWriter, *http.Request)
```

### 目录结构

```
pkg/web/
├── engine.go   # Engine + HandlerFunc + New + Run
├── context.go  # Context 请求响应封装
└── web_test.go
```

### 核心设计

#### 1. 核心类型

```go
// HandlerFunc 是框架的请求处理函数签名。
type HandlerFunc func(*Context)

// Engine 是框架核心，实现 http.Handler。
type Engine struct {
    router *router
}
```

#### 2. 构造函数与服务启动

```go
func New(opts ...Option) *Engine

// Run 启动 HTTP 服务（阻塞）。
func (e *Engine) Run(addr string) error
```

#### 3. Context（基础）

```go
type Context struct {
    Writer     http.ResponseWriter
    Req        *http.Request
    Path       string
    Method     string
    StatusCode int
}

func (c *Context) String(code int, format string, values ...any)
func (c *Context) JSON(code int, obj any)
func (c *Context) HTML(code int, html string)
func (c *Context) Data(code int, data []byte)
func (c *Context) Status(code int)
func (c *Context) SetHeader(key, value string)
func (c *Context) Query(key string) string
func (c *Context) PostForm(key string) string
```

### 测试计划

- [x] 静态 GET 路由正确命中并返回响应
- [x] 静态 POST 路由正确命中
- [x] 未注册路由返回 404
- [x] 方法不匹配返回 404
- [x] Engine 实现 http.Handler（可配合 httptest 测试）
- [x] Context 各响应方法设置正确的状态码与 Content-Type

---

## 阶段二：Trie 前缀树路由

### 目标

支持动态路由参数 `:name` 和通配符 `*filepath`，替换阶段一的简单 map 路由。

### 核心思路

```
路由本质：
  - 把 URL 按 "/" 切分成 part，插入一棵前缀树
  - 查找时逐层匹配，静态节点优先，通配节点兜底
  - 命中节点上挂着完整的 pattern，据此提取参数

关键设计：
  - node.part     — 当前路径片段，如 "user" / ":id" / "*filepath"
  - node.isWild   — 是否为通配节点（: 或 * 开头）
  - node.pattern  — 仅路由终点节点非空，保存完整 pattern
  - matchChild    — 插入用，返回第一个匹配的子节点
  - matchChildren — 查找用，返回所有匹配的子节点（静态优先）
```

### 修改内容

```
pkg/web/
├── trie.go      # node 前缀树
├── router.go    # router：addRoute / getRoute / handle
└── web_test.go  # 新增动态路由测试
```

### 核心设计

#### 1. 节点结构

```go
type node struct {
    pattern  string
    part     string
    children []*node
    isWild   bool
}
```

#### 2. 参数提取

```go
// 命中 /user/:id 时，searchParts[1] 即为 id 的值
// 命中 /*filepath 时，剩余片段用 "/" 拼接为 filepath 的值
func (r *router) getRoute(method, path string) (*node, map[string]string)
```

#### 3. 路由优先级

```
注册 /user/:id 与 /user/list：
  - 请求 /user/list 优先命中静态节点 list
  - 请求 /user/123 命中通配节点 :id
  - 通过 matchChildren 返回顺序 + 递归先静态后通配实现
```

### 测试计划

- [x] 参数路由 `/user/:id` 正确提取 Param
- [x] 参数路由 `/user/:id` 不同 id 都能命中
- [x] 通配路由 `/*filepath` 正确提取剩余路径
- [x] 静态路由优先级高于参数路由
- [x] pattern 解析忽略空片段（双斜杠）
- [x] 未命中路由返回 404

---

## 阶段三：路由分组 + 中间件链

### 目标

支持路由分组（Group）、分组前缀、中间件（Use）与责任链调用（Next/Fail）。

### 核心思路

```
RouterGroup：
  - prefix       — 分组路由前缀（支持嵌套累加）
  - middlewares  — 分组级中间件
  - parent/engine — 指向父分组与 Engine，共享同一 Engine 实例

中间件链：
  - Engine.ServeHTTP 收集所有 prefix 匹配当前请求路径的分组中间件
  - 追加路由 handler，形成 handlers 链
  - Context.index 游标驱动 Next() 逐个调用
  - Fail() 将 index 置为末尾，中断后续 handler
```

### 修改内容

```
pkg/web/
├── engine.go    # RouterGroup、Group、Use、ServeHTTP 中间件收集
├── context.go   # handlers/index、Next、Param、Fail
├── router.go    # handle 追加路由 handler
└── web_test.go  # 新增分组与中间件测试
```

### 核心设计

#### 1. RouterGroup 与 Engine

```go
type RouterGroup struct {
    prefix      string
    middlewares []HandlerFunc
    parent      *RouterGroup
    engine      *Engine
}

type Engine struct {
    *RouterGroup              // 嵌入根分组，Engine 直接拥有 GET/POST/Use
    router *router
    groups []*RouterGroup     // 保存所有分组，供中间件收集
}
```

#### 2. 中间件调度

```go
func (c *Context) Next() {
    c.index++
    for ; c.index < len(c.handlers); c.index++ {
        c.handlers[c.index](c)
    }
}

func (c *Context) Fail(code int, msg string) {
    c.index = len(c.handlers) // 中断链
    c.JSON(code, H{"message": msg})
}
```

#### 3. 内置中间件

```go
func Logger() HandlerFunc                              // 记录状态码、URI、耗时
func Recovery() HandlerFunc                            // defer/recover 捕获 panic，返回 500
func BasicAuth(username, password string) HandlerFunc  // 基础认证示例：演示读取请求头 + Fail 中断链
```

### 测试计划

- [x] 分组前缀正确累加（含嵌套分组）
- [x] 分组级中间件只作用于本分组路由
- [x] 全局中间件（根分组 Use）作用于所有路由
- [x] 中间件链按注册顺序执行（Next 前后逻辑）
- [x] Fail 中断后续 handler
- [x] Param 在 handler 中可读
- [x] Logger 中间件不影响响应
- [x] Recovery 捕获 panic 并返回 500
- [x] BasicAuth 认证失败返回 401、成功放行

---

## 阶段四：HTTP Server 封装增强

### 目标

用 Option 模式配置 `http.Server`，支持优雅关闭，让封装比 gee 的裸 `ListenAndServe` 更实用。

### 核心思路

```
gee 的 Run 直接调用 http.ListenAndServe，不可配置、无法优雅关闭。
本项目封装：
  - Option 模式配置 ReadTimeout / WriteTimeout / IdleTimeout
  - Server() 返回 *http.Server，便于外部控制
  - Run(addr) 用配置好的 http.Server 启动
  - Shutdown(ctx) 优雅关闭，等待在途请求完成
```

### 修改内容

```
pkg/web/
├── option.go    # Option 模式配置 http.Server
└── engine.go    # Server/Run/Shutdown 改造
```

### 核心设计

#### 1. 配置项

```go
type config struct {
    readTimeout  time.Duration
    writeTimeout time.Duration
    idleTimeout  time.Duration
}

type Option func(*config)

func WithReadTimeout(d time.Duration) Option
func WithWriteTimeout(d time.Duration) Option
func WithIdleTimeout(d time.Duration) Option
```

#### 2. 优雅关闭

```go
func (e *Engine) Server(addr string) *http.Server  // 构造带配置的 Server
func (e *Engine) Run(addr string) error            // 阻塞启动
func (e *Engine) Shutdown(ctx context.Context) error
```

### 测试计划

- [x] Option 正确写入 config（含默认值）
- [x] Server() 返回的 http.Server 带上了超时配置
- [x] Shutdown 能关闭正在运行的服务

---

## 当前目录结构

```
pkg/web/
├── engine.go      # HandlerFunc + RouterGroup + Engine + Run/Shutdown
├── context.go     # Context + H + 请求响应方法 + 中间件链
├── router.go      # router：路由注册/查找/分发
├── trie.go        # node 前缀树
├── middleware.go  # Logger + Recovery 中间件
├── option.go      # Option 模式配置
└── web_test.go    # 全量测试

cmd/web/
└── main.go        # 演示程序
```

## 对外 API 总览

```go
// 创建引擎（可带配置）
r := web.New(
    web.WithReadTimeout(5*time.Second),
    web.WithWriteTimeout(5*time.Second),
)

// 全局中间件
r.Use(web.Logger(), web.Recovery())

// 路由注册
r.GET("/", func(c *web.Context) {
    c.String(http.StatusOK, "hello %s", c.Query("name"))
})
r.GET("/user/:id", func(c *web.Context) {
    c.JSON(http.StatusOK, web.H{"id": c.Param("id")})
})
r.GET("/static/*filepath", func(c *web.Context) {
    c.String(http.StatusOK, "file: %s", c.Param("filepath"))
})

// 路由分组（支持嵌套 + 分组中间件）
v1 := r.Group("/v1")
v1.Use(authMiddleware)
{
    v1.POST("/login", loginHandler)
}

// 启动 / 关闭
r.Run(":9999")
r.Shutdown(ctx)
```

## 关键设计决策

| 决策 | 选择 | 理由 |
|------|------|------|
| 路由结构 | Trie 前缀树（静态优先） | 支持动态参数与通配，查找 O(路径深度)，与 gee 一致 |
| 兼容标准库 | Engine 实现 http.Handler | 可配合 httptest、http.Server 使用，易测试 |
| 中间件调度 | index 游标 + Next 责任链 | 支持前置/后置逻辑与中断，实现简单 |
| 中断机制 | Fail 将 index 置末尾 | 语义清晰，避免引入额外的 abort 标志 |
| panic 处理 | 内置 Recovery 中间件 | Web 服务需避免单个请求 panic 导致进程退出 |
| 服务配置 | Option 模式 | 与项目其他模块保持一致，零依赖 |
| 优雅关闭 | 提供 Server()/Shutdown() | 比 gee 裸 ListenAndServe 更实用，便于测试与生产使用 |
| 零依赖 | 仅标准库 | 符合项目原则 |

## 验证方式

```bash
# 全量测试
go test ./pkg/web/ -v

# 竞态检测
go test ./pkg/web/ -race -v

# 运行演示程序
go run ./cmd/web/

# 全项目检查
go vet ./...
go test ./...
```
