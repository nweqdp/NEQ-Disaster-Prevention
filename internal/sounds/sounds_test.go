package sounds

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSettingsPersistAndSlotsStaySeparate(t *testing.T) {
	dir := t.TempDir()
	m, e := New(dir)
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "http://localhost/api/sounds", strings.NewReader(`{"key":"4","enabled":true,"volume":35,"name":"bell.wav","data":"UklGRg=="}`))
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	loaded, e := New(dir)
	if e != nil {
		t.Fatal(e)
	}
	if loaded.settings["4"].Volume != 35 || loaded.settings["4"].Name != "bell.wav" || !loaded.settings["4"].Enabled {
		t.Fatal("settings not persisted")
	}
	if loaded.settings["3"].Name != "" || loaded.settings["typhoon"].Enabled {
		t.Fatal("other slots modified")
	}
	r = httptest.NewRequest("POST", "http://localhost/api/sounds", strings.NewReader(`{"key":"../bad","volume":20}`))
	w = httptest.NewRecorder()
	m.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal("invalid slot accepted")
	}
}

func TestKmoniSlotsAndTrigger(t *testing.T) {
	m, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"kmoni-1", "kmoni-2", "kmoni-3", "kmoni-4", "kmoni-5-", "kmoni-5+", "kmoni-6-", "kmoni-6+", "kmoni-7"} {
		if _, ok := m.settings[key]; !ok {
			t.Fatal("missing slot", key)
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest("POST", "http://localhost/api/sounds", strings.NewReader("{\"key\":\""+key+"\",\"trigger\":true}")))
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		if m.settings[key].Volume != 80 {
			t.Fatal("trigger changed settings")
		}
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("POST", "http://localhost/api/sounds", strings.NewReader(`{"key":"4","trigger":true}`)))
	if w.Code != 400 {
		t.Fatal("weather trigger accepted")
	}
}

func TestEarthquakeSoundSlotExists(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if setting, ok := m.settings["earthquake"]; !ok || setting.Volume != 80 {
		t.Fatal("missing earthquake information sound slot")
	}
}
