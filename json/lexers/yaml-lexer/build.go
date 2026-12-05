// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package lexer

import (
	stderrors "errors"
	"fmt"
	"strings"

	codes "github.com/go-openapi/core/json/lexers/error-codes"
	"github.com/go-openapi/core/json/lexers/token"
	"github.com/go-openapi/go-yaml/codec"
	yamlerrors "github.com/go-openapi/go-yaml/errors"
	"github.com/go-openapi/go-yaml/parser"
)

// build converts the buffered YAML source into the materialised token stream
// l.toks. It runs once per input, and an error stops it with the tokens
// gathered so far kept.
//
// The conversion is [codec.ToJSONTokens]: go-yaml decides what a YAML document
// is worth in JSON -- the number spellings, the tags, the anchors, the merge
// keys -- and this reads its answer into the token type the JSON lexers share.
// What is left here is a kind-for-kind mapping and the two circuit breakers
// go-yaml does not carry.
func (l *YL) build() {
	l.built = true

	if l.err != nil { // a reader error was already recorded
		return
	}

	src := l.stripBOM()

	// WithMergeKeys folds a bare "<<" whatever version the document is read
	// under. The merge key is a YAML 1.1 type and this lexer reads 1.2, but the
	// documents it is pointed at were written for tools that never left 1.1 and
	// spell a merge without the tag. Asking for 1.1 outright would take "0100"
	// as 64 and "yes" as true with it.
	tokens := codec.ToJSONTokens(src, parser.WithMergeKeys()).OneDocument()

	for tk := range tokens.Tokens() {
		if !l.appendToken(tk, tokens.Depth()) {
			break
		}
	}

	if err := tokens.Err(); err != nil && l.err == nil {
		l.err = convertError(err)
	}
}

// appendToken records one JSON token with the position and nesting level the
// accessors report, and says whether to go on.
func (l *YL) appendToken(tk codec.JSONToken, depth int) bool {
	if l.maxTokens > 0 && len(l.toks) >= l.maxTokens {
		l.err = ErrMaxTokens

		return false
	}

	value := jsonValue(tk)
	if l.maxValueBytes > 0 && len(value) > l.maxValueBytes {
		l.err = codes.ErrMaxValueBytes

		return false
	}
	if l.maxContainerStack > 0 && depth > l.maxContainerStack {
		l.err = codes.ErrMaxContainerStack

		return false
	}

	e := emit{tok: jsonToken(tk, value), lvl: depth}

	// go-yaml reports a 0-based byte offset into the source it was given, and a
	// 1-based line and character column. The mark was taken off before the
	// parse, so its bytes go back on here: it is 3 bytes and one character, all
	// of it on line 1.
	at := uint64(max(tk.At.Offset(), 0))
	e.off = at + uint64(l.bomBytes) //nolint:gosec // bomBytes is 0 or 3
	e.line = int(tk.At.Line)
	e.col = int(tk.At.Column)
	if l.bomBytes > 0 && e.line == 1 {
		e.col++
	}

	l.toks = append(l.toks, e)

	return true
}

// jsonValue is the bytes a token carries, and nil for one that carries none.
//
// The bytes are the string's own and are never written to. A go-yaml token's
// text is either a window into the document or a string the scanner built, so
// it stays readable for as long as the source does.
func jsonValue(tk codec.JSONToken) []byte {
	switch tk.Kind {
	case codec.JSONKey, codec.JSONString, codec.JSONNumber:
		return []byte(tk.Value)
	default:
		return nil
	}
}

// jsonToken is the [token.T] a go-yaml JSON token stands for.
func jsonToken(tk codec.JSONToken, value []byte) token.T {
	switch tk.Kind {
	case codec.JSONObjectStart:
		return token.MakeDelimiter(token.OpeningBracket)
	case codec.JSONObjectEnd:
		return token.MakeDelimiter(token.ClosingBracket)
	case codec.JSONArrayStart:
		return token.MakeDelimiter(token.OpeningSquareBracket)
	case codec.JSONArrayEnd:
		return token.MakeDelimiter(token.ClosingSquareBracket)
	case codec.JSONKey:
		return token.MakeWithValue(token.Key, value)
	case codec.JSONString:
		return token.MakeWithValue(token.String, value)
	case codec.JSONNumber:
		return token.MakeWithValue(token.Number, value)
	case codec.JSONBool:
		return token.MakeBoolean(tk.Bool)
	default:
		return token.NullToken
	}
}

// convertError is the lexer's error for a conversion go-yaml refused.
//
// go-yaml reports what it refused and where; the sentinels here say which of
// those a caller may branch on, and the original is wrapped so the position it
// carries is not lost.
//
// ⚠️ The ErrNotJSON family is told apart by message, because go-yaml gives one
// sentinel to every document JSON has no spelling for and puts the reason in
// the text. TestConvertErrorNamesEachRefusal pins one document per row, so a
// change in go-yaml's wording fails here rather than quietly collapsing two
// refusals into parseError.
func convertError(err error) error {
	switch {
	case stderrors.Is(err, yamlerrors.ErrUnknownAnchor):
		return wrap(ErrUnknownAnchor, err)
	case stderrors.Is(err, yamlerrors.ErrRecursiveAlias):
		return wrap(ErrAliasCycle, err)
	case stderrors.Is(err, yamlerrors.ErrNotJSON):
		return notJSONError(err)
	default:
		return parseError(err)
	}
}

// notJSONError names the refusal go-yaml reported as ErrNotJSON.
func notJSONError(err error) error {
	var reason string
	if carrier, ok := stderrors.AsType[*yamlerrors.Error](err); ok {
		reason = carrier.GetMessage()
	}

	switch {
	case strings.Contains(reason, "several documents"):
		return wrap(ErrMultipleDocuments, err)
	case strings.Contains(reason, "cycle"):
		return wrap(ErrAliasCycle, err)
	case strings.Contains(reason, "cannot be a JSON key"):
		return wrap(ErrComplexKey, err)
	case strings.Contains(reason, "JSON has no number for"):
		return wrap(ErrUnsupportedScalar, err)
	default:
		return wrap(ErrUnsupportedScalar, err)
	}
}

// wrap reports one of this package's sentinels, keeping the go-yaml error under
// it so the position and the wording it carries survive.
func wrap(sentinel Error, err error) error {
	return fmt.Errorf("%w: %w", sentinel, err)
}
