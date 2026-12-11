// Package core defines the transport-neutral module contract.
package core

import (
	"context"
	"fmt"
	"strings"
)

type Request struct {
	Module  string            `json:"module"`
	Command string            `json:"command"`
	Params  map[string]string `json:"params"`
	Actor   string            `json:"-"`
}
type Module interface {
	Name() string
	Execute(context.Context, Request) (any, error)
}
type Router struct{ modules map[string]Module }

func New() *Router { return &Router{modules: map[string]Module{}} }

// Register modules before starting HTTP handlers.
func (r *Router) Register(m Module) {
	if _, ok := r.modules[m.Name()]; ok {
		panic("duplicate module: " + m.Name())
	}
	r.modules[m.Name()] = m
}
func (r *Router) Execute(ctx context.Context, req Request) (any, error) {
	m, ok := r.modules[strings.ToLower(req.Module)]
	if !ok {
		return nil, fmt.Errorf("nieznany moduł: %s", req.Module)
	}
	return m.Execute(ctx, req)
}
