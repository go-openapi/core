// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package lexer

import "bytes"

var bomUTF8 = []byte{0xEF, 0xBB, 0xBF} //nolint:gochecknoglobals // immutable 3-byte constant

// stripBOM takes a UTF-8 byte order mark off the front of the input and records
// how many bytes went, so the positions reported later stand on the caller's
// coordinates rather than the parser's.
func (l *YL) stripBOM() []byte {
	if !bytes.HasPrefix(l.data, bomUTF8) {
		return l.data
	}

	l.bomBytes = len(bomUTF8)

	return l.data[len(bomUTF8):]
}
