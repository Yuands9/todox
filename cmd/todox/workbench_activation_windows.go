package main

import (
	"log"
	"sync/atomic"

	"github.com/vivaui/viva/app"
	"golang.org/x/sys/windows"
)

const openWorkbenchEventName = `Local\TodoX.OpenWorkbench.v1`

type workbenchActivation struct {
	request, stop windows.Handle
	done          chan struct{}
}

func newWorkbenchActivation() (*workbenchActivation, error) {
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	request, err := windows.CreateEvent(nil, 0, 0, windows.StringToUTF16Ptr(openWorkbenchEventName))
	if err != nil {
		if request != 0 {
			windows.CloseHandle(request)
		}
		windows.CloseHandle(stop)
		return nil, err
	}
	return &workbenchActivation{request: request, stop: stop}, nil
}

func (activation *workbenchActivation) listen(application *app.Application, open func()) {
	activation.done = make(chan struct{})
	go func() {
		defer close(activation.done)
		// Wait for shutdown first if both events are signaled.
		events := []windows.Handle{activation.stop, activation.request}
		var queued atomic.Bool
		for {
			event, err := windows.WaitForMultipleObjects(events, false, windows.INFINITE)
			if err != nil {
				log.Printf("等待工作台唤起事件失败：%v", err)
				return
			}
			if event != windows.WAIT_OBJECT_0+1 {
				return
			}
			if queued.CompareAndSwap(false, true) {
				application.Post(func() {
					queued.Store(false)
					open()
				})
			}
		}
	}()
}

func (activation *workbenchActivation) close() {
	if activation.request == 0 {
		return
	}
	if activation.done != nil {
		windows.SetEvent(activation.stop)
		<-activation.done
	}
	windows.CloseHandle(activation.request)
	windows.CloseHandle(activation.stop)
	activation.request = 0
}
