package service

import (
	"errors"
	"testing"
)

func TestErrNotConfigured(t *testing.T) {
	if ErrNotConfigured == nil || !errors.Is(ErrNotConfigured, ErrNotConfigured) {
		t.Fatal("ErrNotConfigured sentinel invalid")
	}
}
