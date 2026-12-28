package domain

import (
	"bytes"
	"errors"
	"io"
	"strconv"
)

const (
	stderrChunkBytes = 256 << 10
	// 変数 1 つの長さの上限。読みかけの `$` から先をこれより長くは抱えない。
	stderrVariableBytes = 4 << 10
)

// ParseStderrVariables は標準エラーの `$name = value` を読む。1 行からは最初の
// 1 つだけを読み、同じ名前なら後の行を使う。標準エラーは 100 MB を超えることも
// あるので、全体を少しずつ読み、メモリの量をファイルの大きさや行の長さによらず
// 一定に保つ。
func ParseStderrVariables(stderr io.Reader) (map[string]float64, error) {
	// 数は最後に 1 度だけ読む。同じ変数が何百万行も続くことがある。
	found := map[string]*[]byte{}
	buffer := make([]byte, stderrChunkBytes)
	filled := 0
	// 行の残りを読み飛ばしている途中か。
	skipping := false
	for atEnd := false; !atEnd; {
		n, err := stderr.Read(buffer[filled:])
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		atEnd = err != nil
		data := buffer[:filled+n]
		for len(data) > 0 {
			if skipping {
				end := bytes.IndexByte(data, '\n')
				if end < 0 {
					data = nil
					break
				}
				data, skipping = data[end+1:], false
			}
			start := bytes.IndexByte(data, '$')
			if start < 0 {
				data = nil
				break
			}
			data = data[start:]
			name, value, reachedEnd := scanStderrVariable(data)
			if reachedEnd && !atEnd && len(data) < stderrVariableBytes {
				break // 続きを読んでから決める
			}
			if value == nil {
				data = data[1:]
				continue
			}
			stored := found[string(name)]
			if stored == nil {
				stored = new([]byte)
				found[string(name)] = stored
			}
			*stored = append((*stored)[:0], value...)
			skipping = true
		}
		filled = copy(buffer, data)
	}
	variables := make(map[string]float64, len(found))
	for name, value := range found {
		if number, err := strconv.ParseFloat(string(*value), 64); err == nil {
			variables[name] = number
		}
	}
	return variables, nil
}

// scanStderrVariable は `$` で始まる data の先頭にある変数を読む。形が違えば
// value は nil。reachedEnd は、data に続きがあれば結果が変わりうることを示す。
func scanStderrVariable(data []byte) (name, value []byte, reachedEnd bool) {
	at := 1
	skip := func(accept func(byte) bool) {
		for at < len(data) && accept(data[at]) {
			at++
		}
	}
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	isLetter := func(c byte) bool { return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
	isSpace := func(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\f' }

	if at < len(data) && !isLetter(data[at]) {
		return nil, nil, false
	}
	skip(func(c byte) bool { return isLetter(c) || isDigit(c) })
	name = data[1:at]
	skip(isSpace)
	if at == len(data) || data[at] != '=' {
		return nil, nil, at == len(data)
	}
	at++
	skip(isSpace)
	start := at
	if at < len(data) && data[at] == '-' {
		at++
	}
	digits := at
	skip(isDigit)
	if at == digits {
		return nil, nil, at == len(data)
	}
	end := at
	if at < len(data) && data[at] == '.' {
		at++
		fraction := at
		skip(isDigit)
		if at > fraction {
			end = at
		}
	}
	return name, data[start:end], at == len(data)
}
