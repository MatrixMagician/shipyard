// Package store holds short-code to URL mappings.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"sync"
)

var ErrNotFound = errors.New("link not found")

const (
	alphabet   = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	codeLength = 7
)

// Store is the persistence boundary. Memory is for local runs and tests;
// Postgres is what runs in the cluster, shared by every replica.
type Store interface {
	Create(ctx context.Context, url string) (code string, err error)
	Resolve(ctx context.Context, code string) (url string, err error)
	// Ping reports whether the store can serve requests; it backs /readyz.
	Ping(ctx context.Context) error
}

type Memory struct {
	mu    sync.RWMutex
	links map[string]string
}

func NewMemory() *Memory {
	return &Memory{links: make(map[string]string)}
}

func (m *Memory) Create(_ context.Context, url string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for {
		code, err := randomCode()
		if err != nil {
			return "", err
		}
		if _, taken := m.links[code]; !taken {
			m.links[code] = url
			return code, nil
		}
	}
}

func (m *Memory) Resolve(_ context.Context, code string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	url, ok := m.links[code]
	if !ok {
		return "", ErrNotFound
	}
	return url, nil
}

func (m *Memory) Ping(context.Context) error { return nil }

func randomCode() (string, error) {
	b := make([]byte, codeLength)
	max := big.NewInt(int64(len(alphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = alphabet[n.Int64()]
	}
	return string(b), nil
}
