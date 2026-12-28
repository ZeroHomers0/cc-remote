package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

func computerID(secret string) string {
	if !strings.HasPrefix(secret, "ccr1.") {
		return ""
	}
	digest := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(digest[:])
}

func Connect(ctx context.Context, endpoint string, s Service, ready func()) error {
	h := http.Header{"Authorization": []string{"Bearer " + s.secret}}
	if id := computerID(s.secret); id != "" {
		h.Set("X-Computer", id)
	}
	dial := *websocket.DefaultDialer
	dial.HandshakeTimeout = 12 * time.Second
	c, res, err := dial.DialContext(ctx, endpoint, h)
	if err != nil {
		if res != nil {
			return fmt.Errorf("worker HTTP %d", res.StatusCode)
		}
		return err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	c.SetReadLimit(8192)
	ready()
	done := make(chan struct{})
	defer close(done)
	incoming := make(chan Packet, 1)
	go func() {
		defer close(incoming)
		for {
			c.SetReadDeadline(time.Now().Add(85 * time.Second))
			_, raw, err := c.ReadMessage()
			if err != nil {
				return
			}
			if string(raw) == "pong" {
				continue
			}
			var p Packet
			if json.Unmarshal(raw, &p) != nil || len(p.ID) != 36 {
				return
			}
			select {
			case incoming <- p:
			case <-done:
				return
			}
		}
	}()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			c.SetWriteDeadline(time.Now().Add(6 * time.Second))
			if err = c.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
				return err
			}
		case p, ok := <-incoming:
			if !ok {
				return fmt.Errorf("connection closed")
			}
			response := s.Handle(p)
			c.SetWriteDeadline(time.Now().Add(6 * time.Second))
			if err = c.WriteJSON(response); err != nil {
				return err
			}
		}
	}
}
