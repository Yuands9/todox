package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"todox/internal/todo"
)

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
