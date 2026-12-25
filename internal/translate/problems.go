package translate

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// ReadProblems reads the file in which the translator reports problems with
// its task or environment, a line each (the translate-pending skill): the
// lines without their list marker, an indented line joined to the one before
// it, and those in known left out. A file that is not there reports nothing.
func ReadProblems(path string, known []string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []string
	for _, line := range strings.Split(string(data), "\n") {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		item, marked := strings.CutPrefix(text, "- ")
		if !marked {
			item, marked = strings.CutPrefix(text, "* ")
		}
		if indented := line[0] == ' ' || line[0] == '\t'; indented && !marked && len(all) > 0 {
			all[len(all)-1] += " " + text
			continue
		}
		all = append(all, strings.TrimSpace(item))
	}
	problems := slices.DeleteFunc(all, func(p string) bool { return slices.Contains(known, p) })
	if len(problems) == 0 {
		return nil, nil
	}
	return problems, nil
}
