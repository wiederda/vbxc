// Package fastcgi betreibt einen VBXW-Handler über einen FastCGI-Listener.
package fastcgi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/fcgi"
	"sync"
	"time"
)

// Serve übernimmt den Listener und beendet den Betrieb bei Abbruch von ctx.
// Der Handler verwendet dieselbe Site wie der Standalone-Server.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler, grace time.Duration) error {
	if listener == nil || handler == nil {
		return errors.New("fastcgi: Listener und Handler sind erforderlich")
	}
	if grace <= 0 {
		return errors.New("fastcgi: Shutdown-Frist muss positiv sein")
	}
	tracked := &trackedListener{Listener: listener, connections: make(map[*trackedConn]struct{}), drained: make(chan struct{})}
	guard := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !tracked.beginRequest() {
			http.Error(w, "Server wird beendet", http.StatusServiceUnavailable)
			return
		}
		defer tracked.endRequest()
		handler.ServeHTTP(w, r)
	})
	served := make(chan error, 1)
	go func() { served <- fcgi.Serve(tracked, guard) }()
	select {
	case err := <-served:
		tracked.stop()
		tracked.closeConnections()
		return fmt.Errorf("fastcgi: Serve: %w", err)
	case <-ctx.Done():
	}
	tracked.stop()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-tracked.drained:
		return nil
	case <-timer.C:
		tracked.closeConnections()
		return fmt.Errorf("fastcgi: Shutdown-Frist abgelaufen: %w", context.DeadlineExceeded)
	}
}

type trackedListener struct {
	net.Listener
	mu          sync.Mutex
	connections map[*trackedConn]struct{}
	requests    int
	stopping    bool
	drained     chan struct{}
	drainOnce   sync.Once
}

func (l *trackedListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopping {
		_ = c.Close()
		return nil, net.ErrClosed
	}
	tracked := &trackedConn{Conn: c, owner: l}
	l.connections[tracked] = struct{}{}
	return tracked, nil
}

func (l *trackedListener) beginRequest() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopping {
		return false
	}
	l.requests++
	return true
}

func (l *trackedListener) endRequest() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests--
	l.checkDrained()
}

func (l *trackedListener) stop() {
	l.mu.Lock()
	l.stopping = true
	l.checkDrained()
	l.mu.Unlock()
	_ = l.Listener.Close()
}

// checkDrained wird unter l.mu aufgerufen.
func (l *trackedListener) checkDrained() {
	if l.stopping && l.requests == 0 && len(l.connections) == 0 {
		l.drainOnce.Do(func() { close(l.drained) })
	}
}

func (l *trackedListener) closeConnections() {
	l.mu.Lock()
	connections := make([]*trackedConn, 0, len(l.connections))
	for c := range l.connections {
		connections = append(connections, c)
	}
	l.mu.Unlock()
	for _, c := range connections {
		_ = c.Close()
	}
}

type trackedConn struct {
	net.Conn
	owner *trackedListener
	once  sync.Once
}

func (c *trackedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		c.owner.mu.Lock()
		delete(c.owner.connections, c)
		c.owner.checkDrained()
		c.owner.mu.Unlock()
	})
	return err
}
