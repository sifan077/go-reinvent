package web

import (
	"log"
	"net/http"
	"runtime/debug"
	"time"
)

// Logger 返回一个记录请求信息的中间件：状态码、URI 与处理耗时。
func Logger() HandlerFunc {
	return func(c *Context) {
		start := time.Now()

		c.Next() // 先执行后续 handler，完成后才能拿到最终状态码与耗时

		log.Printf("[web] %d %s in %v",
			c.StatusCode, c.Req.RequestURI, time.Since(start))
	}
}

// Recovery 返回一个 panic 恢复中间件：捕获后续 handler 的 panic，
// 避免单个请求导致整个进程退出，并返回 500。
func Recovery() HandlerFunc {
	return func(c *Context) {
		defer func() {
			if r := recover(); r != nil {
				// 打印 panic 值与堆栈，便于排查
				log.Printf("[web] panic: %v\n%s", r, debug.Stack())
				c.StatusCode = http.StatusInternalServerError
				c.String(http.StatusInternalServerError, "Internal Server Error: %v", r)
			}
		}()
		c.Next()
	}
}

// BasicAuth 返回一个基础认证中间件（示例中间件，演示中间件读取请求头并中断链）。
func BasicAuth(username, password string) HandlerFunc {
	return func(c *Context) {
		u, p, ok := c.Req.BasicAuth()
		if !ok || u != username || p != password {
			c.SetHeader("WWW-Authenticate", `Basic realm="restricted"`)
			c.Fail(http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Next()
	}
}
