package api

import _ "embed"

// RoutesJSON embeds the descriptor-driven HTTP routing contract in the server binary.
//
//go:embed routes.json
var RoutesJSON []byte
