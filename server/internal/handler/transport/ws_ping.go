package transport

import (
	"time"

	clientv1 "finga/api/gen/client/v1"
)

// ping answers at once, on the read loop, once its limit allows.
func (conn *Connection) ping(c *Context) {
	if !conn.allow(c, LimitPing) {
		return
	}
	p, _ := c.Message.Data.(*clientv1.Ping)
	conn.out.Reply("", &clientv1.Pong{ClientTime: p.GetClientTime(), ServerTime: time.Now().UnixMilli()})
}
