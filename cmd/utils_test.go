package cmd

import (
	"testing"
)

func TestAverageStringLen(t *testing.T) {
	tests := []struct {
		name     string
		input    []string
		expected int
	}{
		{
			name:     "empty slice",
			input:    []string{},
			expected: 0,
		},
		{
			name:     "single string",
			input:    []string{"hello"},
			expected: 5,
		},
		{
			name:     "multiple strings",
			input:    []string{"hi", "hello", "world"},
			expected: 4,
		},
		{
			name:     "strings with different lengths",
			input:    []string{"a", "bb", "ccc"},
			expected: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := averageStringLen(tt.input)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestAverageLineLen(t *testing.T) {
	tests := []struct {
		name     string
		input    []string
		expected int
	}{
		{
			name:     "empty slice",
			input:    []string{},
			expected: 0,
		},
		{
			name:     "single line",
			input:    []string{"hello"},
			expected: 5,
		},
		{
			name:     "multiple lines",
			input:    []string{"hi", "hello", "world"},
			expected: 4,
		},
		{
			name:     "two lines",
			input:    []string{"short", "very long line"},
			expected: 9,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := averageLineLen(tt.input)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}
