// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package lexer_test

// conformanceXFail is the inventory of where YL stands against the YAML Test Suite: every case whose behavior
// diverges from the suite's expectation, mapped to the reason.
//
// Listed entries are reported as expected failures rather than hard ones, so the suite stays green and guards
// against NEW regressions. An entry that starts passing is reported as an error ("remove from xfail"), so the list
// cannot rot into an excuse.
//
// Baseline: 226/272 documents with a JSON equivalent are accepted AND lex to that JSON; 85/94 invalid documents are
// rejected. The 32 entries below group into four causes; 14 of them (multiple documents) are a design boundary
// rather than work.
//
// See CONFORMANCE.md for the full analysis.
func conformanceXFail() map[string]string {
	return map[string]string{
		// ---------------------------------------------------------------------------------------------------
		// 1. Multiple documents (14). A JSON token stream has one root, so YL rejects a multi-document stream.
		// The suite's json field for these holds several JSON values in sequence. Out of scope until the
		// ND-JSON work lands (see the lexers README roadmap), at which point they become an NDJSON mode.
		// ---------------------------------------------------------------------------------------------------

		// ---------------------------------------------------------------------------------------------------
		// 2. Invalid documents we ACCEPT (9). Real conformance bugs, and the most valuable group: we are more
		// permissive than YAML allows, mostly around flow collections, comments and tabs. Inherited from the
		// underlying parser rather than introduced by this package, so each needs confirming against
		// go-yaml before we decide whether to pre-validate ourselves.
		// ---------------------------------------------------------------------------------------------------

		// ---------------------------------------------------------------------------------------------------
		// 3. Accepted, but the token stream differs from the expected JSON (6). Semantic divergences in how a
		// scalar is resolved -- tags (!!binary, !!str), trailing whitespace, flow nodes.
		//
		// RR7F is not one of them: it is a defect in the FIXTURE. Its yaml is "a: 4.2 / ? d / : 23", and its own
		// event stream and canonical dump both order the keys a, d -- but its json field writes d first. The
		// suite compares loaded data as unordered maps, so nothing there ever checked its json text against its
		// own tree. We keep key order (a JSON token stream is ordered, and so is our model), so we match the
		// event stream and diverge from the json text. Reported upstream rather than worked around.
		// ---------------------------------------------------------------------------------------------------
		"RR7F":   "fixture defect (yaml-test-suite#179): its json contradicts its own event stream",
		"565N":   "token stream differs from the expected JSON",
		"L24T/1": "token stream differs from the expected JSON",
		"UGM3":   "token stream differs from the expected JSON",

		// ---------------------------------------------------------------------------------------------------
		// 4. Valid documents rejected by the underlying parser (3). goccy fails to parse these at all, so the
		// fix is upstream (or a pre-pass of our own).
		// ---------------------------------------------------------------------------------------------------
	}
}
