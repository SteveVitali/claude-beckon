package config

import (
	"fmt"
	"strings"
)

// Severity separates a value this build cannot honour (Error: the lower
// layer's value is used instead) from a key it does not recognise (Warning: a
// newer version may, so it is never fatal — REQ-CF-1).
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Problem is one thing wrong with one layer, located by source and key.
type Problem struct {
	Severity Severity
	// Source is the file path, "environment" or "flags".
	Source  string
	Key     string
	Message string
}

func (p Problem) String() string {
	parts := []string{string(p.Severity), p.Source}
	if p.Key != "" {
		parts = append(parts, p.Key)
	}
	return strings.Join(append(parts, p.Message), ": ")
}

// Problems is every problem found, in the order found.
type Problems []Problem

// HasErrors reports whether any problem is an Error.
func (ps Problems) HasErrors() bool {
	for _, p := range ps {
		if p.Severity == Error {
			return true
		}
	}
	return false
}

func (ps *Problems) errorf(source, key, format string, args ...any) {
	*ps = append(*ps, Problem{Error, source, key, fmt.Sprintf(format, args...)})
}

func (ps *Problems) warnf(source, key, format string, args ...any) {
	*ps = append(*ps, Problem{Warning, source, key, fmt.Sprintf(format, args...)})
}
