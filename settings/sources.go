package settings

import (
	"fmt"
	"regexp"
	"slices"
)

var sourceName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _.-]{0,63}$`)

// ValidSourceName reports whether name can be used as a top-level folder name.
func ValidSourceName(name string) bool {
	return sourceName.MatchString(name)
}

// CheckSources returns an error naming the first source that does not exist, so
// that nobody is granted a name before a directory stands behind it.
func (s *Settings) CheckSources(names []string) error {
	for _, name := range names {
		if !slices.ContainsFunc(s.Sources, func(source Source) bool { return source.Name == name }) {
			return fmt.Errorf("unknown source %q", name)
		}
	}
	return nil
}
