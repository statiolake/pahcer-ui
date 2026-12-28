package domain

import "unicode/utf8"

// ExcerptSideBytes は抜粋の先頭と末尾それぞれの上限。
const ExcerptSideBytes = 512 << 10

// Excerpt はケースのファイルの先頭と末尾。標準エラーは 100 MB を超えることが
// あるので、画面に出すときなどはこれを使い、手間をファイルの大きさによらず
// 一定に保つ。両側の上限に収まるファイルは Head に全体が入る。
type Excerpt struct {
	Head string `json:"head"`
	Tail string `json:"tail"`
	// OmittedBytes は Head と Tail の間で省いた量。0 なら Head が全体。
	OmittedBytes int64 `json:"omittedBytes"`
}

// NewCutExcerpt は途中を省いた抜粋を作る。切れ目で割れた文字は省いた側に含める。
func NewCutExcerpt(head, tail string, size int64) Excerpt {
	for range utf8.UTFMax - 1 {
		if r, width := utf8.DecodeLastRuneInString(head); r != utf8.RuneError || width != 1 {
			break
		}
		head = head[:len(head)-1]
	}
	for range utf8.UTFMax - 1 {
		if tail == "" || utf8.RuneStart(tail[0]) {
			break
		}
		tail = tail[1:]
	}
	return Excerpt{Head: head, Tail: tail, OmittedBytes: size - int64(len(head)) - int64(len(tail))}
}
