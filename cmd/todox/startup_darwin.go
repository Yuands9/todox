package main

/*
#include <stdlib.h>
#include "desktop_darwin.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

func todoLoginStartup() (bool, error) {
	return C.TXLoginStartup() != 0, nil
}

func setTodoLoginStartup(enabled bool) error {
	value := C.int(0)
	if enabled {
		value = 1
	}
	if message := C.TXSetLoginStartup(value); message != nil {
		defer C.free(unsafe.Pointer(message))
		return errors.New(C.GoString(message))
	}
	return nil
}
