// Package ent hosts Ent schema definitions and the go:generate directive.
package ent

//go:generate go run -mod=mod entgo.io/ent/cmd/ent generate --feature sql/upsert ./schema --target ./gen

// On Go 1.27+, entc may fail with "package context without types".
// Generate with Go 1.26.x until ent supports 1.27.
