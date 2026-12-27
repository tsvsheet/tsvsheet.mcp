package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMainRunsTheArguments(t *testing.T) {
	original := os.Args
	t.Cleanup(func() { os.Args = original })
	os.Args = []string{"tsvsheet-mcp", "--version"}
	assert.NotPanics(t, main)
}
