// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package lexer_test

import (
	"testing"

	"github.com/go-openapi/testify/v2/assert"

	yamllexer "github.com/go-openapi/core/json/lexers/yaml-lexer"
)

// TestConvertErrorNamesEachRefusal pins one document per row of convertError.
//
// ⚠️ go-yaml gives one sentinel, ErrNotJSON, to every document JSON has no spelling for, and
// puts the reason in the message. convertError tells them apart by that text, so a change in
// go-yaml's wording would silently collapse a named refusal into a generic parse error. Each
// row here fails instead.
func TestConvertErrorNamesEachRefusal(t *testing.T) {
	for name, tc := range map[string]struct {
		src  string
		want error
	}{
		"a second document":  {"a: 1\n---\nb: 2\n", yamllexer.ErrMultipleDocuments},
		"an infinity":        {"v: .inf\n", yamllexer.ErrUnsupportedScalar},
		"a NaN":              {"v: .nan\n", yamllexer.ErrUnsupportedScalar},
		"a sequence key":     {"? [a, b]\n: v\n", yamllexer.ErrComplexKey},
		"a mapping key":      {"? {a: 1}\n: v\n", yamllexer.ErrComplexKey},
		"an alias to a list": {"d: &a [x]\nm:\n  *a : v\n", yamllexer.ErrComplexKey},
		"an unknown anchor":  {"b: *missing\n", yamllexer.ErrUnknownAnchor},
	} {
		t.Run(name, func(t *testing.T) {
			l := yamllexer.NewWithBytes([]byte(tc.src))
			for range l.Tokens() { //nolint:revive // the error state is what is under test
			}

			assert.ErrorIsf(t, l.Err(), tc.want, "%q reported %v", tc.src, l.Err())
		})
	}
}
