package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func TestStageSettingsAppliesEachChangeImmediately(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := &model{store: store, theme: seriesTheme(false), settings: todo.DefaultSettings()}
	settings := m.settings
	settings.FocusMinutes++
	if err := store.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	m.reload()
	initial := m.stages[0]
	m.openSettings()
	m.showSettingsSection(m.settingsDraft, settingsStages)
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.settingsView(c, false) }})
	canvas := new(gfx.Canvas)
	session, err := headless.Open(m.configureTaskWorkspace(page, canvas, app.Config{Width: 1040, Height: 680}), canvas, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		check(session.ClickLabel(label))
	}
	requireStages := func(names ...string) []todo.Stage {
		t.Helper()
		stages, err := store.Stages()
		if err != nil || len(stages) != len(names) {
			t.Fatalf("expected saved stages %v, got %+v, %v", names, stages, err)
		}
		for index, name := range names {
			if stages[index].Name != name {
				t.Fatalf("expected saved stages %v, got %+v", names, stages)
			}
		}
		return stages
	}
	if _, err := session.Locate("button:保存设置"); err == nil {
		t.Fatal("stage settings still have a separate save action")
	}
	click("button:新增阶段")
	click("textfield:阶段名称")
	check(session.Type("验收"))
	click("button:确定")
	created := requireStages(initial.Name, "验收")[1]
	taskID, err := store.Save(todo.Task{Title: "待验收任务"}, time.Now())
	check(err)
	check(store.SetState(taskID, todo.Active, created.ID, time.Now()))
	from, err := session.Locate("button:排序 验收")
	check(err)
	to, err := session.Locate("button:排序 进行中")
	check(err)
	x, y := to.Bounds.X+to.Bounds.Width/2, to.Bounds.Y+2
	check(session.Press(from.Bounds.X+from.Bounds.Width/2, from.Bounds.Y+from.Bounds.Height/2))
	check(session.Move(x, y))
	check(session.Release(x, y))
	requireStages("验收", initial.Name)
	click("button:排序 验收")
	check(session.Keys("down"))
	requireStages(initial.Name, "验收")
	check(session.Keys("up"))
	requireStages("验收", initial.Name)
	click("button:编辑 验收")
	click("textfield:阶段名称")
	check(session.Keys("cmd+a"))
	check(session.Type(initial.Name))
	click("button:确定")
	if !session.HasText("阶段名称不能重复") {
		t.Fatal("a rejected stage rename did not show its validation error")
	}
	requireStages("验收", initial.Name)
	click("textfield:阶段名称")
	check(session.Keys("cmd+a"))
	check(session.Type("待验收"))
	click("button:确定")
	if saved := requireStages("待验收", initial.Name); saved[0].ID != created.ID || saved[1] != initial {
		t.Fatalf("editing or sorting changed an existing stage ID: %+v", saved)
	}
	click("button:删除 待验收")
	click("button:取消")
	requireStages("待验收", initial.Name)
	click("button:删除 待验收")
	click("button:删除阶段")
	requireStages(initial.Name)
	task, err := store.Task(taskID)
	check(err)
	if task.StageID != initial.ID {
		t.Fatalf("deleting a stage did not move its active task: %+v", task)
	}
	if len(m.stages) != 1 || m.stages[0] != initial || len(m.tasks) != 1 || m.tasks[0].StageID != initial.ID {
		t.Fatalf("workbench did not refresh after deletion: stages=%+v tasks=%+v", m.stages, m.tasks)
	}
	savedSettings, err := store.Settings()
	check(err)
	if savedSettings.FocusMinutes != settings.FocusMinutes {
		t.Fatal("editing stages overwrote other settings")
	}
	click("button:分类")
	if !session.HasText("分类") || session.HasText("分类管理") {
		t.Fatal("the category settings heading still uses its old name")
	}
}

func TestSettingsActionsStayNearTheirControls(t *testing.T) {
	m := &model{theme: seriesTheme(false), settings: todo.DefaultSettings()}
	m.openSettings()
	form := m.settingsDraft
	form.section = settingsReminders
	form.quietEnabled = true
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.settingsView(c, true) }})
	const width, height = 410, 460
	session, err := headless.Open(ui.Configure(page, app.Config{Width: width, Height: height}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	bounds := func(label string) gfx.Rect {
		t.Helper()
		hit, err := session.Locate(label)
		if err != nil {
			t.Fatal(err)
		}
		return hit.Bounds
	}
	before := bounds("button:保存设置")
	if before.Bottom() >= bounds("button:增加专注分钟数").Y {
		t.Fatalf("reminder save is outside its heading: %+v", before)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: 180, Y: 300, DeltaY: 220}); err != nil {
		t.Fatal(err)
	}
	if before != bounds("button:保存设置") {
		t.Fatal("reminder heading action moved while scrolling the fields")
	}
	form.section = settingsStorage
	form.keep = "12"
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: 185, Y: 350, DeltaY: 1800, Precise: true}); err != nil {
		t.Fatal(err)
	}
	backupSave, backupFrequency := bounds("button:保存备份设置"), bounds("combobox:备份频率")
	if gap := backupFrequency.Y - backupSave.Bottom(); gap < 0 || gap > 60 {
		t.Fatalf("backup save is detached from its fields: %+v, %+v", backupSave, backupFrequency)
	}
	form.section = settingsAI
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if bounds("button:新增配置").Bottom() >= 290 {
		t.Fatal("adding a profile is detached from the AI heading")
	}
	form.aiEditing = true
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if bounds("button:保存配置").Bottom() >= bounds("textfield:配置名称").Y {
		t.Fatal("saving a profile is detached from its heading")
	}
}

func TestSavedAIKeyVisibilityAndCopy(t *testing.T) {
	const testKey = "todox-test-key-123"
	profile := todo.AIProfile{ID: "test-visibility", Name: "本地测试模型", Provider: "custom",
		Model: "test", Endpoint: "https://example.com/v1"}
	settings := todo.DefaultSettings()
	settings.AIProfiles = []todo.AIProfile{profile}
	m := &model{theme: seriesTheme(false), settings: settings}
	m.openSettings()
	m.showSettingsSection(m.settingsDraft, settingsAI)
	form := m.settingsDraft
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.settingsView(c, false) }})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 1030, Height: 670}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	account := credentialAccount(profile)
	if err := app.StoreSecret(credentialService, account, []byte(testKey)); err != nil {
		t.Fatal(err)
	}
	defer app.DeleteSecret(credentialService, account)
	click := func(label string) {
		t.Helper()
		if err := session.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
	}
	click("button:编辑")
	if !form.secret.Secure || form.secret.Text() != "" || !form.aiHasSavedKey {
		t.Fatal("saved key is not masked on entry")
	}
	input, err := session.Locate("API 密钥")
	if err != nil {
		t.Fatal(err)
	}
	eye, err := session.Locate("button:显示密钥")
	if err != nil || eye.Bounds.X < input.Bounds.X || eye.Bounds.X+eye.Bounds.Width > input.Bounds.X+input.Bounds.Width {
		t.Fatalf("visibility action is not inside the input: %v", err)
	}
	click("button:显示密钥")
	if form.secret.Secure || !form.secret.ReadOnly || form.secret.Text() != testKey || form.aiDirty() {
		t.Fatal("reveal did not show the existing key without marking it edited")
	}
	visible := false
	for _, item := range session.Snapshot().Texts {
		visible = visible || strings.Contains(item.Value, testKey)
	}
	if !visible {
		t.Fatal("the revealed value was not rendered")
	}
	click("button:复制 API 密钥")
	if session.Driver().Clipboard() != testKey {
		t.Fatal("copy button did not copy the saved key")
	}
	session.Driver().SetClipboard("test clipboard")
	click("API 密钥")
	for _, key := range []rune{'a', 'c'} {
		if handled, err := session.Driver().ShortcutChord(gfx.ModifierControl, key); err != nil || !handled {
			t.Fatalf("Ctrl+%c was not handled: %v", key, err)
		}
	}
	if session.Driver().Clipboard() != testKey {
		t.Fatal("Ctrl+C did not copy the saved key")
	}
	click("button:隐藏密钥")
	if !form.secret.Secure || form.secret.ReadOnly || form.secret.Text() != "" || form.aiDirty() {
		t.Fatal("hiding did not release the displayed key")
	}
	if _, err := session.Locate("button:复制 API 密钥"); err == nil {
		t.Fatal("copy button remained visible after hiding")
	}
	click("button:显示密钥")
	click("button:通用")
	click("button:AI")
	if !form.secret.Secure || form.secret.Text() != "" || form.aiDirty() {
		t.Fatal("leaving the AI section did not hide the key")
	}
}

func TestAIProfileDefaultAndLegacyCredentials(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings := todo.DefaultSettings()
	settings.AIEndpoint, settings.AIModel = "https://example.com/v1", "old"
	m := &model{store: store, settings: settings}
	legacy := m.settings.ModelProfile()
	form := &settingsForm{aiEditing: true, aiProfile: todo.AIProfile{Name: "备用", Endpoint: legacy.Endpoint, Model: "new"}}
	m.saveAISettings(form)
	profiles := m.settings.ModelProfiles()
	if len(profiles) != 2 || m.settings.ModelProfile() != legacy || form.aiEditing {
		t.Fatalf("legacy/default model was lost when adding a second profile: %+v", profiles)
	}
	other := profiles[1]
	if credentialAccount(legacy) == credentialAccount(other) {
		t.Fatal("two models at the same endpoint share a credential")
	}
	previousKey := credentialAccount(other)
	other.Endpoint = "https://another.example/v1"
	if credentialAccount(other) == previousKey {
		t.Fatal("editing the endpoint would reuse the old endpoint's credential")
	}
	m.saveAIProfiles(profiles, other.ID, "")
	saved, err := store.Settings()
	if err != nil || saved.ModelProfile().ID != other.ID {
		t.Fatalf("default model was not saved: %+v %v", saved.ModelProfile(), err)
	}
}

func TestReadTodoReleases(t *testing.T) {
	current, _ := releaseVersion(todoVersion)
	newer := fmt.Sprintf("v%d.0.0", current[0]+1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `[{"tag_name":%q,"body":"notes"},{"tag_name":"v1.0.0","prerelease":true},{"tag_name":"v9.0.0","draft":true}]`, newer)
	}))
	defer server.Close()
	releases, err := readTodoReleases(t.Context(), server.URL+"/releases")
	if err != nil || len(releases) != 1 || releases[0].Notes != "notes" {
		t.Fatalf("expected only the stable published release, got %+v, %v", releases, err)
	}
	if !newerThanTodo(releases[0].Tag) || newerThanTodo(todoVersion) || newerThanTodo("0.2.0-rc1") {
		t.Fatal("version comparison must distinguish stable releases from the current and pre-release versions")
	}
	if _, err := readTodoReleases(t.Context(), server.URL+"/not-found"); err == nil {
		t.Fatal("a missing repository should fail")
	}
}
