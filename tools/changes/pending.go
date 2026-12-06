package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
)

const readmeName = "README.md"

type pendingFile struct {
	path   string
	change changelog.Change
}

func loadPending(dir string) ([]pendingFile, []error) {
	entries, err := os.ReadDir(filepath.Join(dir, changesDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []error{fmt.Errorf("read %s: %w", changesDir, err)}
	}

	var files []pendingFile
	var problems []error
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name == readmeName || !strings.HasSuffix(name, ".md") {
			continue
		}
		relative := path.Join(changesDir, name)
		if entry.Type()&fs.ModeSymlink != 0 {
			problems = append(problems, fmt.Errorf("%s: symlinks are not allowed as change files", relative))
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, relative))
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", relative, err))
			continue
		}
		change, err := changelog.ParseChange(relative, content)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		files = append(files, pendingFile{path: relative, change: change})
	}
	return files, problems
}
