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

func SelectedText(ctx context.Context) (text, source string, err error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	var application, message *C.char
	result := C.txSelectedText(&application, &message)
	defer C.free(unsafe.Pointer(result))
	defer C.free(unsafe.Pointer(application))
	defer C.free(unsafe.Pointer(message))
	if message != nil {
		return "", "", errors.New(C.GoString(message))
	}
	return C.GoString(result), C.GoString(application), ctx.Err()
}

func OCR(ctx context.Context, picture []byte) (string, error) {
	if err := ctx.Err(); err != nil || len(picture) == 0 {
		return "", err
	}
	result := C.TXRecognize(unsafe.Pointer(&picture[0]), C.ulong(len(picture)))
	defer C.free(unsafe.Pointer(result))
	return C.GoString(result), ctx.Err()
}
