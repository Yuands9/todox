package desktop

/*
#include <stdlib.h>
#include "desktop_darwin.h"
*/
import "C"

import (
	"context"
	"errors"
	"unsafe"
)

func SelectedText(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var message *C.char
	result := C.txSelectedText(&message)
	defer C.free(unsafe.Pointer(result))
	defer C.free(unsafe.Pointer(message))
	if message != nil {
		return "", errors.New(C.GoString(message))
	}
	return C.GoString(result), ctx.Err()
}

func OCR(ctx context.Context, picture []byte) (string, error) {
	if err := ctx.Err(); err != nil || len(picture) == 0 {
		return "", err
	}
	result := C.TXRecognize(unsafe.Pointer(&picture[0]), C.ulong(len(picture)))
	defer C.free(unsafe.Pointer(result))
	return C.GoString(result), ctx.Err()
}
