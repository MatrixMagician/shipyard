// Package store holds short-code to URL mappings.
package store

import (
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

// Store is the persistence boundary. The in-memory implementation is enough
// for the local platform; a Postgres implementation arrives with Crossplane.
type Store interface {
	Create(url string) (code string, err error)
	Resolve(code string) (url string, err error)
}

type Memory struct {
	mu    sync.RWMutex
	links map[string]string
}

func NewMemory() *Memory {
	return &Memory{links: make(map[string]string)}
}

func (m *Memory) Create(url string) (string, error) {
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

func (m *Memory) Resolve(code string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	url, ok := m.links[code]
	if !ok {
		return "", ErrNotFound
	}
	return url, nil
}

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
