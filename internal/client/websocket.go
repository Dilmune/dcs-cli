package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
)

const (
	WSTypeSubscribe   = "subscribe"
	WSTypeUnsubscribe = "unsubscribe"
	WSTypePing        = "ping"
)

const (
	WSTypeEvent = "event"
	WSTypeError = "error"
	WSTypePong  = "pong"
)

const (
	WSTopicServer     = "server:"
	WSTopicSite       = "site:"
	WSTopicDeployment = "deployment:"
	WSTopicDatabase   = "database:"
	WSTopicStatus     = ":status"
	WSTopicEvents     = ":events"
	WSTopicMetrics    = ":metrics"
	WSTopicDatabases  = ":databases"
)

type WSMessage struct {
	Type    string          `json:"type"`
	Topic   string          `json:"topic,omitempty"`
	Event   string          `json:"event,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type WSConn struct {
	conn *websocket.Conn
}

func (c *Client) DialWS() (*WSConn, error) {
	wsURL := strings.Replace(c.baseURL, "http://", "ws://", 1)
	wsURL = strings.Replace(wsURL, "https://", "wss://", 1)
	wsURL += PathWS

	header := http.Header{}
	header.Set("Authorization", bearerPrefix+c.apiKey)
	header.Set("User-Agent", userAgentPrefix+Version)

	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return nil, c.keyRejected()
		}
		return nil, fmt.Errorf("websocket connect: %w", err)
	}

	return &WSConn{conn: conn}, nil
}

func (ws *WSConn) Subscribe(topic string) error {
	msg := map[string]string{"type": WSTypeSubscribe, "topic": topic}
	if err := ws.conn.WriteJSON(msg); err != nil {
		return fmt.Errorf("subscribe %s: %w", topic, err)
	}
	return nil
}

func (ws *WSConn) Unsubscribe(topic string) error {
	msg := map[string]string{"type": WSTypeUnsubscribe, "topic": topic}
	if err := ws.conn.WriteJSON(msg); err != nil {
		return fmt.Errorf("unsubscribe %s: %w", topic, err)
	}
	return nil
}

func (ws *WSConn) ReadMessage() (*WSMessage, error) {
	var msg WSMessage
	if err := ws.conn.ReadJSON(&msg); err != nil {
		return nil, fmt.Errorf("read ws message: %w", err)
	}
	return &msg, nil
}

func (ws *WSConn) Ping() error {
	msg := map[string]string{"type": WSTypePing}
	if err := ws.conn.WriteJSON(msg); err != nil {
		return fmt.Errorf("ws ping: %w", err)
	}
	return nil
}

func (ws *WSConn) Close() error {
	return ws.conn.Close()
}
