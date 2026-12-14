package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"go-reinvent/pkg/web"
)

func main() {
	// 1. 静态路由 + 基础响应
	fmt.Println("=== 1. 静态路由 + 基础响应 ===")
	staticRouteDemo()

	// 2. 动态参数与通配路由
	fmt.Println("\n=== 2. 动态参数与通配路由 ===")
	paramRouteDemo()

	// 3. 路由分组 + 中间件
	fmt.Println("\n=== 3. 路由分组 + 中间件 ===")
	groupDemo()

	// 4. Panic 恢复
	fmt.Println("\n=== 4. Panic 恢复 ===")
	recoveryDemo()

	// 5. 真实启动服务 + 优雅关闭
	fmt.Println("\n=== 5. 真实启动服务 + 优雅关闭 ===")
	serverDemo()

	fmt.Println("\n=== 演示结束 ===")
}

// request 用 httptest 向引擎发起请求并打印结果（演示无需真实端口）。
func request(e *web.Engine, method, target string) {
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	fmt.Printf("  %s %s -> %d %q\n", method, target, w.Code, strings.TrimSpace(w.Body.String()))
}

func staticRouteDemo() {
	r := web.New()
	r.GET("/", func(c *web.Context) {
		c.HTML(http.StatusOK, "<h1>Hello Web</h1>")
	})
	r.GET("/hello", func(c *web.Context) {
		c.String(http.StatusOK, "hello, %s!", c.Query("name"))
	})
	r.GET("/json", func(c *web.Context) {
		c.JSON(http.StatusOK, web.H{"framework": "web", "version": 1})
	})

	request(r, http.MethodGet, "/")
	request(r, http.MethodGet, "/hello?name=gee")
	request(r, http.MethodGet, "/json")
	request(r, http.MethodGet, "/not-found")
}

func paramRouteDemo() {
	r := web.New()
	r.GET("/user/:id", func(c *web.Context) {
		c.String(http.StatusOK, "user id = %s", c.Param("id"))
	})
	r.GET("/static/*filepath", func(c *web.Context) {
		c.String(http.StatusOK, "serving file: %s", c.Param("filepath"))
	})

	request(r, http.MethodGet, "/user/123")
	request(r, http.MethodGet, "/static/css/main.css")
}

func groupDemo() {
	r := web.New()
	r.Use(web.Logger()) // 全局中间件：记录所有请求

	r.GET("/public", func(c *web.Context) {
		c.String(http.StatusOK, "public endpoint")
	})

	// v1 分组：加认证中间件
	v1 := r.Group("/v1")
	v1.Use(web.BasicAuth("admin", "secret"))
	{
		v1.GET("/hello/:name", func(c *web.Context) {
			c.String(http.StatusOK, "hello %s (v1)", c.Param("name"))
		})

		// 嵌套分组
		admin := v1.Group("/admin")
		admin.GET("/stats", func(c *web.Context) {
			c.JSON(http.StatusOK, web.H{"users": 42, "online": true})
		})
	}

	fmt.Println("  -- 未认证请求 --")
	request(r, http.MethodGet, "/v1/hello/gee")

	fmt.Println("  -- 认证请求 --")
	req := httptest.NewRequest(http.MethodGet, "/v1/hello/gee", nil)
	req.SetBasicAuth("admin", "secret")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	fmt.Printf("  GET /v1/hello/gee -> %d %q\n", w.Code, strings.TrimSpace(w.Body.String()))

	req = httptest.NewRequest(http.MethodGet, "/v1/admin/stats", nil)
	req.SetBasicAuth("admin", "secret")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	fmt.Printf("  GET /v1/admin/stats -> %d %q\n", w.Code, strings.TrimSpace(w.Body.String()))
}

func recoveryDemo() {
	r := web.New()
	r.Use(web.Recovery())
	r.GET("/panic", func(c *web.Context) {
		panic("something went wrong")
	})
	r.GET("/ok", func(c *web.Context) {
		c.String(http.StatusOK, "still alive")
	})

	request(r, http.MethodGet, "/panic")
	request(r, http.MethodGet, "/ok") // panic 后服务仍正常
}

func serverDemo() {
	r := web.New(
		web.WithReadTimeout(5*time.Second),
		web.WithWriteTimeout(5*time.Second),
	)
	r.GET("/ping", func(c *web.Context) {
		c.String(http.StatusOK, "pong")
	})

	// 找一个空闲端口：先监听再关闭，仅用于演示
	srv := r.Server("127.0.0.1:0")
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		fmt.Printf("  获取端口失败: %v\n", err)
		return
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	// 后台启动服务
	errCh := make(chan error, 1)
	go func() { errCh <- r.Run(addr) }()

	// 等待服务就绪后发一个真实 HTTP 请求
	var resp *http.Response
	for i := 0; i < 50; i++ {
		resp, err = http.Get("http://" + addr + "/ping")
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		fmt.Printf("  服务启动失败: %v\n", err)
		return
	}
	fmt.Printf("  GET http://%s/ping -> %d\n", addr, resp.StatusCode)
	resp.Body.Close()

	// 优雅关闭
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := r.Shutdown(ctx); err != nil {
		fmt.Printf("  Shutdown 失败: %v\n", err)
		return
	}
	fmt.Printf("  服务已优雅关闭 (%v)\n", <-errCh)
}
