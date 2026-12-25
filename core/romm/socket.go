package romm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

type SocketEventKind string

const (
	SocketConnected        SocketEventKind = "connected"
	SocketInstallQueued    SocketEventKind = "install:queued"
	SocketInstallCancelled SocketEventKind = "install:cancelled"
)

type SocketEvent struct {
	Kind    SocketEventKind
	Request InstallRequest
}

const (
	socketPath          = "/ws/socket.io/?EIO=4&transport=websocket"
	socketNamespace     = "/devices,"
	defaultPingInterval = 25 * time.Second
	defaultPingTimeout  = 60 * time.Second
)

const connectRefusedDisabled = "disabled"

var (
	errSocketClosed = errors.New("romm: device socket closed by server")
	errSocketNoAck  = errors.New("romm: device socket connect not acknowledged")
)

func (c *Client) Token() string {
	scheme, token, ok := strings.Cut(c.authHeader, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func (c *Client) socketURL() (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", err
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("romm: unsupported scheme %q", u.Scheme)
	}
	return u.String() + socketPath, nil
}

func (c *Client) DeviceSocket(ctx context.Context, token string, events func(SocketEvent)) error {
	target, err := c.socketURL()
	if err != nil {
		return err
	}
	conn, resp, err := websocket.Dial(ctx, target, &websocket.DialOptions{HTTPClient: c.http})
	if err != nil {
		if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
			return &StatusError{Code: resp.StatusCode}
		}
		return err
	}
	defer conn.CloseNow()
	s := &deviceSocket{conn: conn, token: token, events: events, silence: defaultPingInterval + defaultPingTimeout}
	return s.run(ctx)
}

type deviceSocket struct {
	conn      *websocket.Conn
	token     string
	events    func(SocketEvent)
	silence   time.Duration
	ackBy     time.Time
	connected bool
}

func (s *deviceSocket) readTimeout() (time.Duration, error) {
	if s.connected || s.ackBy.IsZero() {
		return s.silence, nil
	}
	left := time.Until(s.ackBy)
	if left <= 0 {
		return 0, errSocketNoAck
	}
	return min(left, s.silence), nil
}

func (s *deviceSocket) run(ctx context.Context) error {
	for {
		timeout, err := s.readTimeout()
		if err != nil {
			return err
		}
		readCtx, cancel := context.WithTimeout(ctx, timeout)
		kind, data, err := s.conn.Read(readCtx)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if _, noAck := s.readTimeout(); noAck != nil {
				return noAck
			}
			return fmt.Errorf("romm: device socket: %w", err)
		}
		if kind != websocket.MessageText || len(data) == 0 {
			continue
		}
		if err := s.handle(ctx, string(data)); err != nil {
			return err
		}
	}
}

func (s *deviceSocket) handle(ctx context.Context, text string) error {
	switch text[0] {
	case '0':
		s.open(text[1:])
		return s.send(ctx, "40"+socketNamespace+s.connectAuth())
	case '1':
		return errSocketClosed
	case '2':
		return s.send(ctx, "3")
	case '4':
		return s.packet(text[1:])
	}
	return nil
}

func (s *deviceSocket) open(body string) {
	var open struct {
		PingInterval int64 `json:"pingInterval"`
		PingTimeout  int64 `json:"pingTimeout"`
	}
	timeout := defaultPingTimeout
	if json.Unmarshal([]byte(body), &open) == nil && open.PingInterval > 0 && open.PingTimeout > 0 {
		timeout = time.Duration(open.PingTimeout) * time.Millisecond
		s.silence = time.Duration(open.PingInterval)*time.Millisecond + timeout
	}
	s.ackBy = time.Now().Add(timeout)
}

func (s *deviceSocket) connectAuth() string {
	b, _ := json.Marshal(map[string]string{"token": s.token})
	return string(b)
}

func (s *deviceSocket) send(ctx context.Context, text string) error {
	if err := s.conn.Write(ctx, websocket.MessageText, []byte(text)); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("romm: device socket: %w", err)
	}
	return nil
}

func (s *deviceSocket) packet(text string) error {
	if text == "" {
		return nil
	}
	rest := text[1:]
	if rest == strings.TrimSuffix(socketNamespace, ",") {
		rest = socketNamespace
	}
	body, ok := strings.CutPrefix(rest, socketNamespace)
	if !ok {
		return nil
	}
	switch text[0] {
	case '0':
		if !s.connected {
			s.connected = true
			s.events(SocketEvent{Kind: SocketConnected})
		}
	case '1':
		return errSocketClosed
	case '2':
		if s.connected {
			s.event(body)
		}
	case '4':
		return connectRefused(connectErrorMessage(body))
	}
	return nil
}

func (s *deviceSocket) event(body string) {
	var parts []json.RawMessage
	if json.Unmarshal([]byte(body), &parts) != nil || len(parts) < 2 {
		return
	}
	var name SocketEventKind
	if json.Unmarshal(parts[0], &name) != nil {
		return
	}
	switch name {
	case SocketInstallQueued, SocketInstallCancelled:
	default:
		return
	}
	var req InstallRequest
	if json.Unmarshal(parts[1], &req) != nil || req.ID == "" {
		return
	}
	s.events(SocketEvent{Kind: name, Request: req})
}

func connectRefused(message string) error {
	if message == connectRefusedDisabled {
		return &StatusError{Code: http.StatusNotFound, Body: message}
	}
	return &StatusError{Code: http.StatusForbidden, Body: message}
}

func connectErrorMessage(body string) string {
	var data struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(body), &data) == nil && data.Message != "" {
		return data.Message
	}
	return body
}
