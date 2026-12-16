package tools

import (
	"strings"
	"testing"
)

func TestSanitizeSlug(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"My Awesome App", "my-awesome-app"},
		{"  hello_world  ", "hello-world"},
		{"api.v2/service!", "api-v2-service"},
		{"---leading-and-trailing---", "leading-and-trailing"},
		{"multiple---hyphens___here", "multiple-hyphens-here"},
		{"UPPERCASE123", "uppercase123"},
		{"!@#$%", ""},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got := SanitizeSlug(tc.input)
			if got != tc.expected {
				t.Errorf("SanitizeSlug(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

func TestValidateSubdomain(t *testing.T) {
	valid := []string{
		"api",
		"my-app-1",
		"a",
		"staging-v2",
		strings.Repeat("a", 63),
	}

	for _, sub := range valid {
		t.Run("valid_"+sub, func(t *testing.T) {
			if err := ValidateSubdomain(sub); err != nil {
				t.Errorf("expected %q to be valid, got error: %v", sub, err)
			}
		})
	}

	invalid := []string{
		"",
		"   ",
		"-starts-with-hyphen",
		"ends-with-hyphen-",
		"has.dot",
		"has_underscore",
		"has space",
		strings.Repeat("a", 64),
	}

	for _, sub := range invalid {
		t.Run("invalid_"+sub, func(t *testing.T) {
			if err := ValidateSubdomain(sub); err == nil {
				t.Errorf("expected %q to be invalid, got nil", sub)
			}
		})
	}
}
