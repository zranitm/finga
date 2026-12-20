package transport

import (
	"time"

	clientv1 "finga/api/gen/client/v1"
)

// ping answers at once, on the read loop, once its limit allows.
func (h *Server) ping(c *Context) {
	if !c.Session.allow(c, LimitPing) {
		return
	}
	p, _ := c.Message.Data.(*clientv1.Ping)
	c.Session.out.Reply("", &clientv1.Pong{ClientTime: p.GetClientTime(), ServerTime: time.Now().UnixMilli()})
}
