package playerclient

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/handler/protocol"
	"finga/pkg/wsconn"
)

// DialOptions say how a connection is made and read.
type DialOptions struct {
	// Origin is sent as the page's origin, for a server that checks it; none sends none.
	Origin string
	// Buffer is how many messages wait unread; 0 is 1,024.
	Buffer int
	// Quit, if set, ends a reader waiting to hand a message on; with Block it is how a caller lets go of it.
	Quit <-chan struct{}
	// Block holds the reader when the buffer is full, so no message is lost, till the caller reads or Quit closes;
	// otherwise a burst nobody waits for is dropped.
	Block bool
	// OnFrame, if set, is told the size of every frame read, as it arrives.
	OnFrame func(size int, at time.Time)
	// OnBadFrame, if set, is told of a frame that wouldn't decode, which is then skipped; a caller that must not miss
	// a server's encoding fault records it here.
	OnBadFrame func(err error)
}

// Conn is a connection to the world: a reader decoding every message the server sends, and a sender numbering the ones
// it sends.
type Conn struct {
	ws    *websocket.Conn
	codec *wsconn.ProtoCodec
	// Msgs are the messages read, in order.
	Msgs chan wsconn.Message
	// Done closes when the reader ends: the connection closed.
	Done chan struct{}
	seq  uint32
}

// Dial opens the WebSocket of the server at base (its http origin), without saying Hello.
func Dial(ctx context.Context, base string, o DialOptions) (*Conn, error) {
	var header http.Header
	if o.Origin != "" {
		header = http.Header{"Origin": {o.Origin}}
	}
	ws, _, err := websocket.Dial(
		ctx,
		"ws"+strings.TrimPrefix(base, "http")+"/ws",
		&websocket.DialOptions{HTTPHeader: header, Subprotocols: []string{protocol.SubprotocolProto}},
	)
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(-1) // a Welcome carries the whole inventory
	buffer := o.Buffer
	if buffer == 0 {
		buffer = 1024
	}
	c := &Conn{
		ws:    ws,
		codec: protocol.ClientCodec(wsconn.Binary),
		Msgs:  make(chan wsconn.Message, buffer),
		Done:  make(chan struct{}),
	}
	go c.read(o)
	return c, nil
}

func (c *Conn) read(o DialOptions) {
	defer close(c.Done)
	for {
		_, data, err := c.ws.Read(context.Background())
		if err != nil {
			return
		}
		if o.OnFrame != nil {
			o.OnFrame(len(data), time.Now())
		}
		m, err := c.codec.Decode(data)
		if err != nil {
			if o.OnBadFrame != nil {
				o.OnBadFrame(err)
			}
			continue
		}
		if !o.Block {
			select {
			case c.Msgs <- m:
			default: // a burst nobody waits for
			}
			continue
		}
		select {
		case c.Msgs <- m:
		case <-o.Quit:
			return
		}
	}
}

// Send numbers and sends a message; reqID, if set, is what its Response will carry.
func (c *Conn) Send(ctx context.Context, reqID string, d proto.Message) error {
	c.seq++
	return c.SendMessage(ctx, wsconn.Message{Seq: c.seq, ReqID: reqID, Data: d})
}

// SendMessage sends m as it is, its Seq and all.
func (c *Conn) SendMessage(ctx context.Context, m wsconn.Message) error {
	data, err := c.codec.Encode(m)
	if err != nil {
		return err
	}
	return c.ws.Write(ctx, websocket.MessageBinary, data)
}

// Hello says who the connection is, as a client does first.
func (c *Conn) Hello(ctx context.Context, token, characterID string) error {
	return c.Send(ctx, "", &clientv1.Hello{Token: token, ProtocolVersion: protocol.Version, CharacterId: characterID})
}

// Await is the first message that matches, within d; the ones before it are passed over.
func (c *Conn) Await(ctx context.Context, d time.Duration, match func(wsconn.Message) bool) (wsconn.Message, error) {
	timeout := time.NewTimer(d)
	defer timeout.Stop()
	for {
		select {
		case m := <-c.Msgs:
			if match(m) {
				return m, nil
			}
		case <-c.Done:
			return wsconn.Message{}, errors.New("the connection closed")
		case <-timeout.C:
			return wsconn.Message{}, errors.New("no answer in " + d.String())
		case <-ctx.Done():
			return wsconn.Message{}, ctx.Err()
		}
	}
}

// Close ends the connection with a normal close, saying why.
func (c *Conn) Close(reason string) { _ = c.ws.Close(websocket.StatusNormalClosure, reason) }

// CloseNow drops the connection without the closing handshake.
func (c *Conn) CloseNow() { _ = c.ws.CloseNow() }
