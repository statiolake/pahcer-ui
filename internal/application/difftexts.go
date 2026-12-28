package application

import "slices"

// DiffTexts は 2 つの実行の差分を、画面側で並べて描けるように前後の全文で返す。
type DiffTexts struct {
	ResolvedDiff
	// Files は変わったソースコードのすべて。
	Files []string `json:"files"`
	// File は Old と New がどのファイルのものか。変わったファイルがなければ空。
	File string `json:"file"`
	Old  string `json:"old"`
	New  string `json:"new"`
}

// LoadTexts は file の前後を返す。file が空か、変わったファイルでなければ、
// 変わったファイルの最初のもの (たいていは解答の本体) を選ぶ。
func (d Diff) LoadTexts(executionIDs []string, file string) (DiffTexts, error) {
	resolved, err := d.Resolve(executionIDs)
	result := DiffTexts{ResolvedDiff: resolved, Files: []string{}}
	if err != nil || resolved.Status != DiffShown {
		return result, err
	}
	if result.Files, err = d.ChangedSourceFiles(resolved); err != nil || len(result.Files) == 0 {
		return result, err
	}
	result.File = result.Files[0]
	if slices.Contains(result.Files, file) {
		result.File = file
	}
	if result.Old, err = d.contentIfExists(resolved.Older.CommitHash, result.File); err != nil {
		return result, err
	}
	result.New, err = d.contentIfExists(resolved.Newer.CommitHash, result.File)
	return result, err
}

// contentIfExists は、そのコミットにファイルがなければ空を返す。
func (d Diff) contentIfExists(commitHash, file string) (string, error) {
	files, err := d.Git.FilesAt(commitHash)
	if err != nil || !slices.Contains(files, file) {
		return "", err
	}
	return d.Git.FileContentAt(commitHash, file)
}
