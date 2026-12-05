// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package lexer

import "fmt"

// Error is a sentinel error type for YAML-specific lexing conditions that have no
// counterpart in the JSON lexer's error-codes package.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrMultipleDocuments is returned when the YAML input holds more than one document
	// (separated by "---"): a JSON token stream has a single root.
	ErrMultipleDocuments Error = "YAML input holds multiple documents, but a JSON token stream has a single root"

	// ErrUnsupportedScalar is returned for YAML scalars with no JSON representation
	// (.inf, -.inf, .nan).
	ErrUnsupportedScalar Error = "YAML scalar has no JSON representation (infinity or NaN)"

	// ErrComplexKey is returned for a non-scalar mapping key (a sequence or mapping used
	// as a key via the "? :" explicit-key syntax): JSON object keys must be strings.
	ErrComplexKey Error = "YAML mapping key is not a scalar, but JSON object keys must be strings"

	// ErrInvalidNumber was returned when a node the parser typed as a number could not be
	// normalised to a JSON number.
	//
	// Deprecated: nothing produces it. go-yaml decides what a scalar is worth in JSON and
	// keeps the digits the document wrote wherever JSON spells the number the same way, so
	// there is no separate normalisation step to fail.
	ErrInvalidNumber Error = "YAML number cannot be represented as a JSON number"

	// ErrMaxTokens is returned when the total number of emitted tokens exceeds the
	// budget set by WithMaxTokens (billion-laughs circuit breaker).
	ErrMaxTokens Error = "circuit breaker stopped lexing because the maximum number of tokens has been reached"

	// ErrAliasCycle is returned when an alias resolves into one of its own ancestors,
	// which would expand forever.
	ErrAliasCycle Error = "YAML alias forms a cycle"

	// ErrUnknownAnchor is returned when an alias references an anchor that was never defined.
	ErrUnknownAnchor Error = "YAML alias references an unknown anchor"

	// ErrUnsupportedNode was returned for an AST node kind the lexer did not handle.
	//
	// Deprecated: nothing produces it. This package no longer walks an AST; it reads the
	// JSON tokens go-yaml hands over, and a construct JSON cannot hold is refused there.
	ErrUnsupportedNode Error = "unsupported YAML node"
)

// parseError wraps an error reported by the YAML parser.
func parseError(err error) error {
	return fmt.Errorf("YAML parse error: %w", err)
}
