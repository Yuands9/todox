package main

/*
#include <Security/Security.h>
#include <stdlib.h>
#include "desktop_darwin.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"github.com/vivaui/viva/app"
	"todox/internal/todo"
)

// Match the identity used by older Mac builds, including the data directory.
func (m *model) macAIAccount(profile todo.AIProfile, suffix string) *C.char {
	kind := "key"
	if suffix == "-headers" {
		kind = "headers"
	}
	dir, id, endpoint, purpose := C.CString(m.store.Dir), C.CString(profile.ID), C.CString(profile.Endpoint), C.CString(kind)
	defer C.free(unsafe.Pointer(dir))
	defer C.free(unsafe.Pointer(id))
	defer C.free(unsafe.Pointer(endpoint))
	defer C.free(unsafe.Pointer(purpose))
	return C.TXCredentialAccount(dir, id, endpoint, purpose)
}

func (m *model) loadAISecret(profile todo.AIProfile, suffix string) ([]byte, error) {
	account := m.macAIAccount(profile, suffix)
	defer C.free(unsafe.Pointer(account))
	var secret *C.char
	var length C.ulong
	if status := C.TXLoadAISecret(account, &secret, &length); status != 0 {
		return nil, keychainError(status)
	}
	defer C.free(unsafe.Pointer(secret))
	data := C.GoBytes(unsafe.Pointer(secret), C.int(length))
	clear(unsafe.Slice((*byte)(unsafe.Pointer(secret)), int(length)))
	return data, nil
}

func (m *model) saveAISecret(profile todo.AIProfile, suffix, value string) error {
	account := m.macAIAccount(profile, suffix)
	defer C.free(unsafe.Pointer(account))
	return keychainError(C.TXWriteAISecret(account, (*C.char)(unsafe.Pointer(unsafe.StringData(value))), C.ulong(len(value))))
}

func (m *model) deleteAISecret(profile todo.AIProfile, suffix string) error {
	account := m.macAIAccount(profile, suffix)
	defer C.free(unsafe.Pointer(account))
	return keychainError(C.TXWriteAISecret(account, nil, 0))
}

func keychainError(status C.int) error {
	if status == 0 {
		return nil
	}
	if status == C.errSecItemNotFound {
		return app.ErrSecretNotFound
	}
	message := C.TXKeychainError(status)
	defer C.free(unsafe.Pointer(message))
	return errors.New(C.GoString(message))
}
