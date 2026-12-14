package web

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// H 是 JSON 响应的便捷映射类型。
type H map[string]any

// Context 封装一次请求的上下文：原始对象、请求信息、响应信息以及中间件链状态。
type Context struct {
	// 原始对象
	Writer http.ResponseWriter
	Req    *http.Request

	// 请求信息
	Path   string
	Method string
	Params map[string]string

	// 响应信息
	StatusCode int

	// 中间件链
	handlers []HandlerFunc
	index    int // 当前执行到的 handler 下标，初始为 -1
}

func newContext(w http.ResponseWriter, req *http.Request) *Context {
	return &Context{
		Writer: w,
		Req:    req,
		Path:   req.URL.Path,
		Method: req.Method,
		index:  -1,
	}
}

// Next 驱动中间件责任链：从当前游标继续执行下一个 handler。
// 中间件可在 c.Next() 前后分别实现前置与后置逻辑。
func (c *Context) Next() {
	c.index++
	for ; c.index < len(c.handlers); c.index++ {
		c.handlers[c.index](c)
	}
}

// Param 返回路由参数（如 /user/:id 中的 id，/*filepath 中的 filepath）。
func (c *Context) Param(key string) string {
	return c.Params[key]
}

// Query 返回 URL 查询参数。
func (c *Context) Query(key string) string {
	return c.Req.URL.Query().Get(key)
}

// PostForm 返回表单参数（含 URL 查询参数）。
func (c *Context) PostForm(key string) string {
	return c.Req.FormValue(key)
}

// Status 设置响应状态码。
func (c *Context) Status(code int) {
	c.StatusCode = code
	c.Writer.WriteHeader(code)
}

// SetHeader 设置响应头。
func (c *Context) SetHeader(key, value string) {
	c.Writer.Header().Set(key, value)
}

// String 以 text/plain 返回格式化字符串。
func (c *Context) String(code int, format string, values ...any) {
	c.SetHeader("Content-Type", "text/plain")
	c.Status(code)
	_, _ = c.Writer.Write([]byte(fmt.Sprintf(format, values...)))
}

// JSON 以 application/json 返回对象。
func (c *Context) JSON(code int, obj any) {
	c.SetHeader("Content-Type", "application/json")
	c.Status(code)
	if err := json.NewEncoder(c.Writer).Encode(obj); err != nil {
		http.Error(c.Writer, err.Error(), http.StatusInternalServerError)
	}
}

// Data 返回原始字节数据。
func (c *Context) Data(code int, data []byte) {
	c.Status(code)
	_, _ = c.Writer.Write(data)
}

// HTML 以 text/html 返回 HTML 字符串。
func (c *Context) HTML(code int, html string) {
	c.SetHeader("Content-Type", "text/html")
	c.Status(code)
	_, _ = c.Writer.Write([]byte(html))
}

// Fail 返回错误 JSON，并把游标置到末尾以中断后续 handler。
func (c *Context) Fail(code int, msg string) {
	c.index = len(c.handlers)
	c.JSON(code, H{"message": msg})
}
