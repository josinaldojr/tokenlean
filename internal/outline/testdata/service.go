// Package svc is a golden fixture.
package svc

import (
	"fmt"
	"strings"
)

const (
	// Version is the API version.
	Version = "1.0"
	Name    = "svc"
)

var ErrNotFound = fmt.Errorf("not found {%s}", "x")

// Server handles requests.
type Server struct {
	mu    chan struct{}
	hooks map[string]func() error
}

type (
	ID                        int
	Pair[K comparable, V any] struct {
		Key K
		Val V
	}
)

// Handler is implemented by endpoints.
type Handler interface {
	Serve(req string) (string, error)
}

// NewServer builds a server.
func NewServer() *Server {
	raw := `{ not a block }`
	_ = raw
	return &Server{}
}

// Start runs the server.
func (s *Server) Start(
	addr string,
	opts ...string,
) error {
	if strings.Contains(addr, "}") {
		return nil
	}
	return nil
}

func (p Pair[K, V]) Swap() Pair[V, K] { return Pair[V, K]{} }

func init() {}
