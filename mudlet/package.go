// Package mudlet embeds the distributable client without external build dependencies.
package mudlet

import _ "embed"

// Package is the installable ZIP-based Mudlet package.
//
//go:embed ArkadiaBot.mpackage
var Package []byte
