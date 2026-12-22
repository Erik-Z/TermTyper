package database

import (
	"testing"

	"termtyper/internal/ports"
)

func TestEmailExists(t *testing.T) {
	store := setupTestStore(t)

	exists, err := store.EmailExists("nobody@test.com")
	if err != nil {
		t.Fatalf("EmailExists failed: %v", err)
	}
	if exists {
		t.Error("expected email not to exist")
	}

	createTestUser(t, store, "someone@test.com")

	exists, err = store.EmailExists("someone@test.com")
	if err != nil {
		t.Fatalf("EmailExists failed: %v", err)
	}
	if !exists {
		t.Error("expected email to exist")
	}
}

func TestAuthenticateUser(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "auth@test.com")

	got, err := store.AuthenticateUser("auth@test.com", "password123")
	if err != nil {
		t.Fatalf("AuthenticateUser failed: %v", err)
	}
	if got.Id != user.Id {
		t.Errorf("expected id %d, got %d", user.Id, got.Id)
	}

	if _, err := store.AuthenticateUser("auth@test.com", "wrong-password"); err == nil {
		t.Error("expected wrong password to fail")
	}
}

func TestUpdateDisplayName(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "name@test.com")

	if err := store.UpdateDisplayName(user.Id, "New Name"); err != nil {
		t.Fatalf("UpdateDisplayName failed: %v", err)
	}

	got, err := store.AuthenticateUser("name@test.com", "password123")
	if err != nil {
		t.Fatalf("AuthenticateUser failed: %v", err)
	}
	if got.DisplayName != "New Name" {
		t.Errorf("expected display name New Name, got %q", got.DisplayName)
	}
}

func TestChangePassword(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "pw@test.com")

	if err := store.ChangePassword(user.Id, "wrong-password", "newpassword123"); err != ports.ErrInvalidPassword {
		t.Errorf("wrong current password error = %v, want ports.ErrInvalidPassword", err)
	}

	if err := store.ChangePassword(user.Id, "password123", "newpassword123"); err != nil {
		t.Fatalf("ChangePassword failed: %v", err)
	}

	if _, err := store.AuthenticateUser("pw@test.com", "password123"); err == nil {
		t.Error("the old password should stop working")
	}
	if _, err := store.AuthenticateUser("pw@test.com", "newpassword123"); err != nil {
		t.Errorf("the new password should work: %v", err)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "cfg@test.com")

	cfg, err := store.Config(user.Id)
	if err != nil {
		t.Fatalf("Config failed: %v", err)
	}
	if cfg.Time != 30 || cfg.Words != 30 {
		t.Errorf("expected default config, got %+v", cfg)
	}

	cfg.Time = 60
	cfg.Theme = "Magenta"
	if err := store.UpdateConfig(user.Id, cfg); err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}

	got, err := store.Config(user.Id)
	if err != nil {
		t.Fatalf("Config failed: %v", err)
	}
	if got.Time != 60 || got.Theme != "Magenta" {
		t.Errorf("expected saved config, got %+v", got)
	}

	if err := store.UpdateConfig(user.Id, ports.UserConfig{}); err == nil {
		t.Error("expected validation error for an invalid config")
	}
}
