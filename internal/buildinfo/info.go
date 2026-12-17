// Package buildinfo reports the version compiled into the running binary.
package buildinfo

import (
	"context"
	"fmt"
	"runtime/debug"

	"arkadia-bot/internal/core"
)

const Release = "0.10.14"

func Version() string {
	v := "v" + Release
	if bi, ok := debug.ReadBuildInfo(); ok {
		var rev, dirty string
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.modified":
				dirty = s.Value
			}
		}
		if len(rev) >= 12 {
			v += "+" + rev[:12]
			if dirty == "true" {
				v += ".dirty"
			}
		}
	}
	return v
}

type Service struct{}

func (Service) Name() string { return "info" }
func (Service) Execute(_ context.Context, req core.Request) (any, error) {
	if req.Command != "version" {
		return nil, fmt.Errorf("Nieznana komenda info")
	}
	return "Arkadia Bot " + Version(), nil
}
