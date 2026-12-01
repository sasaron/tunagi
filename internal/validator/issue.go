package validator

import (
	"fmt"
	"slices"
)

type Level int

const (
	Warning Level = iota
	Error
)

func (l Level) String() string {
	if l == Error {
		return "error"
	}
	return "warning"
}

type Issue struct {
	Level   Level
	Where   string
	Message string
}

func (i Issue) String() string {
	return fmt.Sprintf("%s: %s: %s", i.Level, i.Where, i.Message)
}

func HasError(issues []Issue) bool {
	return slices.ContainsFunc(issues, func(i Issue) bool { return i.Level == Error })
}

type checker struct {
	issues []Issue
}

func (c *checker) add(level Level, where, format string, args ...any) {
	c.issues = append(c.issues, Issue{Level: level, Where: where, Message: fmt.Sprintf(format, args...)})
}
