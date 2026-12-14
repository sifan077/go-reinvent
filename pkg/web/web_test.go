package web

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// ==================== 阶段一：Engine + 静态路由测试 ====================

// serve 用 httptest 发起请求并返回响应记录，避免真实监听端口。
func serve(e *Engine, method, target string, body ...string) *httptest.ResponseRecorder {
	var req *http.Request
	if len(body) > 0 {
		req = httptest.NewRequest(method, target, strings.NewReader(body[0]))
		// FormValue 依赖此 Content-Type 才会解析表单体
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func TestStaticRoute_GET(t *testing.T) {
	e := New()
	e.GET("/hello", func(c *Context) {
		c.String(http.StatusOK, "hello, %s!", "web")
	})

	w := serve(e, http.MethodGet, "/hello")
	if w.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200", w.Code)
	}
	if w.Body.String() != "hello, web!" {
		t.Fatalf("响应体 = %q, want %q", w.Body.String(), "hello, web!")
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain" {
		t.Fatalf("Content-Type = %q, want text/plain", ct)
	}
}

func TestStaticRoute_POST(t *testing.T) {
	e := New()
	e.POST("/submit", func(c *Context) {
		c.String(http.StatusOK, "got: %s", c.PostForm("name"))
	})

	w := serve(e, http.MethodPost, "/submit", "name=gee")
	if w.Code != http.StatusOK || w.Body.String() != "got: gee" {
		t.Fatalf("POST 响应异常: code=%d body=%q", w.Code, w.Body.String())
	}
}

func TestStaticRoute_NotFound(t *testing.T) {
	e := New()
	e.GET("/exists", func(c *Context) { c.String(http.StatusOK, "ok") })

	w := serve(e, http.MethodGet, "/missing")
	if w.Code != http.StatusNotFound {
		t.Fatalf("未注册路由状态码 = %d, want 404", w.Code)
	}
}

func TestStaticRoute_MethodMismatch(t *testing.T) {
	e := New()
	e.GET("/only-get", func(c *Context) { c.String(http.StatusOK, "ok") })

	w := serve(e, http.MethodPost, "/only-get")
	if w.Code != http.StatusNotFound {
		t.Fatalf("方法不匹配状态码 = %d, want 404", w.Code)
	}
}

func TestEngine_ImplementsHTTPHandler(t *testing.T) {
	var _ http.Handler = New()
}

func TestContext_ResponseMethods(t *testing.T) {
	tests := []struct {
		name        string
		handler     HandlerFunc
		wantCode    int
		wantCT      string
		wantBody    string
		wantJSONObj bool
	}{
		{
			name:     "String",
			handler:  func(c *Context) { c.String(http.StatusCreated, "hi %d", 7) },
			wantCode: http.StatusCreated, wantCT: "text/plain", wantBody: "hi 7",
		},
		{
			name:     "HTML",
			handler:  func(c *Context) { c.HTML(http.StatusOK, "<b>bold</b>") },
			wantCode: http.StatusOK, wantCT: "text/html", wantBody: "<b>bold</b>",
		},
		{
			name:     "Data",
			handler:  func(c *Context) { c.Data(http.StatusOK, []byte("raw")) },
			wantCode: http.StatusOK, wantBody: "raw",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := New()
			e.GET("/x", tt.handler)
			w := serve(e, http.MethodGet, "/x")
			if w.Code != tt.wantCode {
				t.Fatalf("状态码 = %d, want %d", w.Code, tt.wantCode)
			}
			if tt.wantCT != "" && w.Header().Get("Content-Type") != tt.wantCT {
				t.Fatalf("Content-Type = %q, want %q", w.Header().Get("Content-Type"), tt.wantCT)
			}
			if w.Body.String() != tt.wantBody {
				t.Fatalf("响应体 = %q, want %q", w.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestContext_JSON(t *testing.T) {
	e := New()
	e.GET("/json", func(c *Context) {
		c.JSON(http.StatusOK, H{"name": "gee", "ok": true})
	})

	w := serve(e, http.MethodGet, "/json")
	if w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", w.Header().Get("Content-Type"))
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v, body=%q", err, w.Body.String())
	}
	if got["name"] != "gee" || got["ok"] != true {
		t.Fatalf("JSON 内容异常: %v", got)
	}
}

func TestContext_Query(t *testing.T) {
	e := New()
	e.GET("/q", func(c *Context) {
		c.String(http.StatusOK, "%s", c.Query("name"))
	})

	w := serve(e, http.MethodGet, "/q?name=web")
	if w.Body.String() != "web" {
		t.Fatalf("Query 结果 = %q, want web", w.Body.String())
	}
}

// ==================== 阶段二：Trie 前缀树路由测试 ====================

func TestParamRoute(t *testing.T) {
	e := New()
	e.GET("/user/:id", func(c *Context) {
		c.String(http.StatusOK, "id=%s", c.Param("id"))
	})

	for _, id := range []string{"1", "42", "abc"} {
		w := serve(e, http.MethodGet, "/user/"+id)
		if w.Code != http.StatusOK {
			t.Fatalf("/user/%s 状态码 = %d, want 200", id, w.Code)
		}
		if w.Body.String() != "id="+id {
			t.Fatalf("/user/%s 响应 = %q, want %q", id, w.Body.String(), "id="+id)
		}
	}
}

func TestWildcardRoute(t *testing.T) {
	e := New()
	e.GET("/static/*filepath", func(c *Context) {
		c.String(http.StatusOK, "file=%s", c.Param("filepath"))
	})

	tests := []struct{ path, want string }{
		{"/static/a.txt", "file=a.txt"},
		{"/static/css/main.css", "file=css/main.css"},
	}
	for _, tt := range tests {
		w := serve(e, http.MethodGet, tt.path)
		if w.Code != http.StatusOK {
			t.Fatalf("%s 状态码 = %d, want 200", tt.path, w.Code)
		}
		if w.Body.String() != tt.want {
			t.Fatalf("%s 响应 = %q, want %q", tt.path, w.Body.String(), tt.want)
		}
	}

	// /static/ 末尾无文件名：parsePattern 忽略空片段，无法进入通配节点，与 gee 行为一致返回 404
	if w := serve(e, http.MethodGet, "/static/"); w.Code != http.StatusNotFound {
		t.Fatalf("/static/ 状态码 = %d, want 404", w.Code)
	}
}

func TestStaticRoutePriority_OverParam(t *testing.T) {
	// 关键：先注册参数路由，再注册静态路由，静态路由仍须优先命中
	e := New()
	e.GET("/user/:id", func(c *Context) { c.String(http.StatusOK, "param:%s", c.Param("id")) })
	e.GET("/user/list", func(c *Context) { c.String(http.StatusOK, "static:list") })

	w := serve(e, http.MethodGet, "/user/list")
	if w.Body.String() != "static:list" {
		t.Fatalf("静态路由应优先命中，实际 = %q", w.Body.String())
	}

	w = serve(e, http.MethodGet, "/user/99")
	if w.Body.String() != "param:99" {
		t.Fatalf("参数路由应命中，实际 = %q", w.Body.String())
	}
}

func TestParsePattern(t *testing.T) {
	tests := []struct {
		pattern string
		want    []string
	}{
		{"/user/:id", []string{"user", ":id"}},
		{"//user//list/", []string{"user", "list"}},
		{"/static/*filepath", []string{"static", "*filepath"}},
		{"/a/:x/*rest/ignored", []string{"a", ":x", "*rest"}},
	}
	for _, tt := range tests {
		got := parsePattern(tt.pattern)
		if strings.Join(got, "|") != strings.Join(tt.want, "|") {
			t.Fatalf("parsePattern(%q) = %v, want %v", tt.pattern, got, tt.want)
		}
	}
}

func TestParamRoute_NotFound(t *testing.T) {
	e := New()
	e.GET("/user/:id", func(c *Context) { c.String(http.StatusOK, "id=%s", c.Param("id")) })

	// /user/1/profile 比 /user/:id 更深，不应命中
	w := serve(e, http.MethodGet, "/user/1/profile")
	if w.Code != http.StatusNotFound {
		t.Fatalf("更深层路径状态码 = %d, want 404", w.Code)
	}
}

// ==================== 阶段三：路由分组 + 中间件链测试 ====================

func TestGroupPrefix_Nested(t *testing.T) {
	e := New()
	v1 := e.Group("/v1")
	admin := v1.Group("/admin")
	admin.GET("/stats", func(c *Context) { c.String(http.StatusOK, "stats") })

	w := serve(e, http.MethodGet, "/v1/admin/stats")
	if w.Code != http.StatusOK || w.Body.String() != "stats" {
		t.Fatalf("嵌套分组路由异常: code=%d body=%q", w.Code, w.Body.String())
	}

	// 分组边界：/v10/admin/stats 不应命中 /v1 分组
	w = serve(e, http.MethodGet, "/v10/admin/stats")
	if w.Code != http.StatusNotFound {
		t.Fatalf("分组边界外的路径状态码 = %d, want 404", w.Code)
	}
}

func TestMiddleware_Order(t *testing.T) {
	var order []string
	e := New()
	e.Use(func(c *Context) {
		order = append(order, "m1-before")
		c.Next()
		order = append(order, "m1-after")
	})
	e.Use(func(c *Context) {
		order = append(order, "m2-before")
		c.Next()
		order = append(order, "m2-after")
	})
	e.GET("/chain", func(c *Context) {
		order = append(order, "handler")
		c.String(http.StatusOK, "ok")
	})

	serve(e, http.MethodGet, "/chain")
	want := "m1-before|m2-before|handler|m2-after|m1-after"
	if got := strings.Join(order, "|"); got != want {
		t.Fatalf("中间件顺序 = %q, want %q", got, want)
	}
}

func TestGroupMiddleware_OnlyInGroup(t *testing.T) {
	e := New()
	e.GET("/public", func(c *Context) { c.String(http.StatusOK, "public") })

	v1 := e.Group("/v1")
	v1.Use(func(c *Context) {
		c.SetHeader("X-Group", "v1")
		c.Next()
	})
	v1.GET("/private", func(c *Context) { c.String(http.StatusOK, "private") })

	// 分组内路由带分组头
	w := serve(e, http.MethodGet, "/v1/private")
	if w.Header().Get("X-Group") != "v1" {
		t.Fatal("分组内路由应带 X-Group 头")
	}

	// 分组外路由不受影响
	w = serve(e, http.MethodGet, "/public")
	if w.Header().Get("X-Group") != "" {
		t.Fatal("分组外路由不应带 X-Group 头")
	}
}

func TestGlobalMiddleware_AllRoutes(t *testing.T) {
	var count int
	e := New()
	e.Use(func(c *Context) { count++; c.Next() })
	e.GET("/a", func(c *Context) { c.String(http.StatusOK, "a") })
	e.GET("/b", func(c *Context) { c.String(http.StatusOK, "b") })

	serve(e, http.MethodGet, "/a")
	serve(e, http.MethodGet, "/b")
	if count != 2 {
		t.Fatalf("全局中间件调用次数 = %d, want 2", count)
	}
}

func TestContext_Fail(t *testing.T) {
	var handlerCalled bool
	e := New()
	e.Use(func(c *Context) {
		c.Fail(http.StatusUnauthorized, "not allowed")
	})
	e.GET("/protected", func(c *Context) {
		handlerCalled = true
		c.String(http.StatusOK, "should not reach")
	})

	w := serve(e, http.MethodGet, "/protected")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("Fail 状态码 = %d, want 401", w.Code)
	}
	if handlerCalled {
		t.Fatal("Fail 后不应继续执行后续 handler")
	}
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["message"] != "not allowed" {
		t.Fatalf("Fail 响应体 = %q", w.Body.String())
	}
}

func TestLogger_Middleware(t *testing.T) {
	e := New()
	e.Use(Logger())
	e.GET("/logged", func(c *Context) { c.String(http.StatusOK, "ok") })

	w := serve(e, http.MethodGet, "/logged")
	if w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("Logger 不应影响响应: code=%d body=%q", w.Code, w.Body.String())
	}
}

func TestRecovery_Middleware(t *testing.T) {
	e := New()
	e.Use(Recovery())
	e.GET("/panic", func(c *Context) { panic("boom") })

	w := serve(e, http.MethodGet, "/panic")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("panic 后状态码 = %d, want 500", w.Code)
	}
	if !strings.Contains(w.Body.String(), "boom") {
		t.Fatalf("panic 响应体 = %q, 应包含 panic 信息", w.Body.String())
	}
}

func TestBasicAuth_Middleware(t *testing.T) {
	e := New()
	v1 := e.Group("/v1")
	v1.Use(BasicAuth("admin", "secret"))
	v1.GET("/secret", func(c *Context) { c.String(http.StatusOK, "secret data") })

	// 未提供认证信息 -> 401
	w := serve(e, http.MethodGet, "/v1/secret")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("未认证状态码 = %d, want 401", w.Code)
	}

	// 提供正确认证信息 -> 200
	req := httptest.NewRequest(http.MethodGet, "/v1/secret", nil)
	req.SetBasicAuth("admin", "secret")
	w = httptest.NewRecorder()
	e.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "secret data" {
		t.Fatalf("认证成功响应异常: code=%d body=%q", w.Code, w.Body.String())
	}
}

// ==================== 阶段四：HTTP Server 封装增强测试 ====================

func TestOption_Apply(t *testing.T) {
	cfg := applyOptions([]Option{
		WithReadTimeout(1 * time.Second),
		WithWriteTimeout(2 * time.Second),
		WithIdleTimeout(3 * time.Second),
	})
	if cfg.readTimeout != time.Second || cfg.writeTimeout != 2*time.Second || cfg.idleTimeout != 3*time.Second {
		t.Fatalf("配置异常: %+v", cfg)
	}

	// 默认值为 0
	defaultCfg := applyOptions(nil)
	if defaultCfg.readTimeout != 0 || defaultCfg.writeTimeout != 0 || defaultCfg.idleTimeout != 0 {
		t.Fatalf("默认配置应全为 0, got %+v", defaultCfg)
	}
}

func TestServer_WithTimeoutConfig(t *testing.T) {
	e := New(
		WithReadTimeout(5*time.Second),
		WithWriteTimeout(6*time.Second),
		WithIdleTimeout(7*time.Second),
	)
	srv := e.Server(":0")
	if srv.ReadTimeout != 5*time.Second || srv.WriteTimeout != 6*time.Second || srv.IdleTimeout != 7*time.Second {
		t.Fatalf("Server 超时配置异常: %+v", srv)
	}
	if srv.Handler != e {
		t.Fatal("Server.Handler 应为 Engine 本身")
	}
}

func TestShutdown(t *testing.T) {
	e := New()
	e.GET("/ping", func(c *Context) { c.String(http.StatusOK, "pong") })

	srv := e.Server("127.0.0.1:0")
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	errCh := make(chan error, 1)
	go func() { errCh <- e.Run(addr) }()

	// 等待服务启动
	var resp *http.Response
	for i := 0; i < 50; i++ {
		resp, err = http.Get("http://" + addr + "/ping")
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("服务未能启动: %v", err)
	}
	resp.Body.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := e.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown 失败: %v", err)
	}
	select {
	case err := <-errCh:
		if err != http.ErrServerClosed {
			t.Fatalf("Run 返回错误 = %v, want http.ErrServerClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run 未在关闭后返回")
	}
}

func TestShutdown_BeforeRun(t *testing.T) {
	e := New()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := e.Shutdown(ctx); err != nil {
		t.Fatalf("未启动时 Shutdown 应返回 nil, got %v", err)
	}
}

// ==================== 并发安全测试 ====================

func TestConcurrentRequests(t *testing.T) {
	e := New()
	e.GET("/user/:id", func(c *Context) {
		c.String(http.StatusOK, "id=%s", c.Param("id"))
	})

	var wg sync.WaitGroup
	errCh := make(chan string, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			w := serve(e, http.MethodGet, "/user/"+string(rune('a'+i%26)))
			if w.Code != http.StatusOK {
				errCh <- w.Body.String()
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Fatalf("并发请求失败: %s", msg)
	}
}
