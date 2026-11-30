package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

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
