package main

import (
	"bytes"
	"errors"
	"github.com/vivaui/viva/app"
	"os"
	"path/filepath"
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

func TestAttachmentImportAndSavePostResultsToWorkspace(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	path := filepath.Join(t.TempDir(), "大附件.bin")
	payload := bytes.Repeat([]byte{0x58}, 8<<20)
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	m := &model{store: store, theme: seriesTheme(false), settings: todo.DefaultSettings()}
	problems := make(chan error, 1)
	err = app.RunApplication(func(application *app.Application) error {
		m.application = application
		m.newTask()
		m.draft.task.Title = "异步附件"
		if err := m.open(false, nil); err != nil {
			return err
		}
		form := m.draft
		m.addPaths(form, []string{path}, false)
		if form.fileWork == "" || len(form.task.Attachments) != 0 {
			return errors.New("attachment read ran on the UI event thread")
		}
		deadline := time.Now().Add(5 * time.Second)
		saved := false
		var check func()
		check = func() {
			if time.Now().After(deadline) {
				problems <- errors.New("attachment operation did not complete")
				application.Quit()
				return
			}
			if !saved && form.fileWork == "" && len(form.task.Attachments) != 0 {
				saved = true
				m.saveTask(form)
				if form.fileWork != savingTask || m.draft != form {
					problems <- errors.New("save did not return while the draft was busy")
					application.Quit()
					return
				}
			}
			if saved && m.draft == nil {
				problems <- nil
				application.Quit()
				return
			}
			application.PostAfter(10*time.Millisecond, check)
		}
		application.PostAfter(10*time.Millisecond, check)
		return nil
	})
	m.workers.Wait()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-problems:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("workspace closed before checking the saved task")
	}
	tasks, err := store.Tasks()
	if err != nil || len(tasks) != 1 {
		t.Fatalf("unexpected saved tasks: %d, %v", len(tasks), err)
	}
	task, err := store.Task(tasks[0].ID)
	if err != nil || len(task.Attachments) != 1 {
		t.Fatalf("attachment metadata missing: %+v, %v", task.Attachments, err)
	}
	file, err := store.Attachment(task.ID, task.Attachments[0].ID)
	if err != nil || !bytes.Equal(file.Data, payload) {
		t.Fatalf("attachment contents changed: size=%d, err=%v", len(file.Data), err)
	}
}
