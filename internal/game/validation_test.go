package game

import "testing"

func TestValidateEmail(t *testing.T) {
	tests := []struct {
		email string
		valid bool
	}{
		{"test@gmail.com", true},
		{"a.b+tag@sub.example.co", true},
		{"USER@EXAMPLE.COM", true},
		{"", false},
		{"test", false},
		{"test@", false},
		{"@gmail.com", false},
		{"test@gmail", false},
		{"test@gmail.c", false},
		{"test@@gmail.com", false},
		{"test@.com", false},
		{"a..b@gmail.com", false},
		{"test gmail.com", false},
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			err := validateEmail(tt.email)
			if tt.valid && err != nil {
				t.Errorf("validateEmail(%q) = %v, want valid", tt.email, err)
			}
			if !tt.valid && err == nil {
				t.Errorf("validateEmail(%q) = nil, want invalid", tt.email)
			}
		})
	}
}
