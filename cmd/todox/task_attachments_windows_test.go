package main

import (
	"errors"
	"github.com/vivaui/viva/app"
	"testing"
	"time"
	"todox/internal/todo"
)

func TestAttachmentPreviewsLoadInDesktopWindow(t *testing.T) {
	m := &model{settings: todo.DefaultSettings(), theme: seriesTheme(false)}
	m.newTask()
	form := m.draft
	m.addAttachment(form, "第一张.png", testTaskPicture(t))
	m.addAttachment(form, "第二张.png", testTaskPicture(t))
	result := make(chan error, 1)
	err := app.RunApplication(func(application *app.Application) error {
		m.application = application
		if err := m.open(true, nil); err != nil {
			return err
		}
		deadline := time.Now().Add(3 * time.Second)
		var check func()
		check = func() {
			if len(form.attachmentImages) == 2 {
				first, second := imageKey(form.task.Attachments[0]), imageKey(form.task.Attachments[1])
				if form.attachmentImages[first].bitmap.Width == 0 || form.attachmentImages[second].bitmap.Width == 0 {
					result <- errors.New("decoded a valid screenshot as an empty preview")
				} else {
					m.removeTaskAttachment(form, 0)
					if len(form.attachmentImages) != 1 || form.attachmentImages[second].bitmap.Width == 0 {
						result <- errors.New("removal discarded another attachment's preview")
					} else {
						result <- nil
					}
				}
				application.Quit()
				return
			}
			if time.Now().After(deadline) {
				result <- errors.New("background attachment previews did not load")
				application.Quit()
				return
			}
			application.PostAfter(20*time.Millisecond, check)
		}
		application.PostAfter(20*time.Millisecond, check)
		return nil
	})
	m.workers.Wait()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("application closed before checking the previews")
	}
}
