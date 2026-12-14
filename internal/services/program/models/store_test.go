package models

import (
	"testing"

	"github.com/rangertaha/hxe/internal/db"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(conn)
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStoreCRUD(t *testing.T) {
	s := newStore(t)

	created, st := s.Create(&Program{Name: "web", Exec: "nginx"})
	if st != StatusCreated || created.ID == 0 {
		t.Fatalf("create: %v %+v", st, created)
	}

	if _, st := s.Create(&Program{Name: "web", Exec: "other"}); st != StatusExists {
		t.Fatalf("duplicate create: got %v, want %v", st, StatusExists)
	}
	if _, st := s.Create(&Program{Name: "noexec"}); st.Code != 400 {
		t.Fatalf("create without exec: got %v", st)
	}

	byName, st := s.Get(&Program{Name: "web"})
	if !st.OK() || byName.ID != created.ID {
		t.Fatalf("get by name: %v %+v", st, byName)
	}
	if _, st := s.Get(&Program{ID: 999}); st != StatusNotFound {
		t.Fatalf("get missing: got %v", st)
	}
	if _, st := s.Get(&Program{}); st != StatusBadRequest {
		t.Fatalf("get empty ref: got %v", st)
	}

	// Update by name, as program files carry no IDs.
	updated, st := s.Update(&Program{Name: "web", Exec: "nginx -g 'daemon off;'", Enabled: true})
	if !st.OK() || updated.ID != created.ID || !updated.Enabled {
		t.Fatalf("update: %v %+v", st, updated)
	}
	got, _ := s.Get(&Program{ID: created.ID})
	if got.Exec != "nginx -g 'daemon off;'" {
		t.Fatalf("update not stored: %q", got.Exec)
	}

	list, st := s.List(nil)
	if !st.OK() || len(list) != 1 {
		t.Fatalf("list: %v %d", st, len(list))
	}

	if _, st := s.Delete(&Program{Name: "web"}); !st.OK() {
		t.Fatalf("delete: %v", st)
	}
	// The name is free again after a delete.
	if _, st := s.Create(&Program{Name: "web", Exec: "nginx"}); st != StatusCreated {
		t.Fatalf("re-create after delete: %v", st)
	}
}

func TestRef(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Program
	}{
		{"12", Program{ID: 12}},
		{"web", Program{Name: "web"}},
		{" 7 ", Program{ID: 7}}, // surrounding space is trimmed
		{"web-2", Program{Name: "web-2"}},
		{"99999999999999999999", Program{Name: "99999999999999999999"}}, // too big for an ID
	} {
		in, want := tc.in, tc.want
		got, err := Ref(in)
		if err != nil || got.ID != want.ID || got.Name != want.Name {
			t.Errorf("Ref(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	if _, err := Ref(""); err == nil {
		t.Error("Ref(\"\") should fail")
	}
}

func TestRelativePwdRejected(t *testing.T) {
	s := newStore(t)
	if _, st := s.Create(&Program{Name: "a", Exec: "x", Dir: "."}); st.Code != 400 {
		t.Errorf("create with relative pwd: %v", st)
	}
	if _, st := s.Create(&Program{Name: "a", Exec: "x", Dir: "/srv"}); st != StatusCreated {
		t.Fatalf("create: %v", st)
	}
	if _, st := s.Update(&Program{Name: "a", Exec: "x", Dir: "srv"}); st.Code != 400 {
		t.Errorf("update with relative pwd: %v", st)
	}
}

func TestColonInNameRejected(t *testing.T) {
	s := newStore(t)
	if _, st := s.Create(&Program{Name: "api:8080", Exec: "x"}); st.Code != 400 {
		t.Errorf("create api:8080: %v", st)
	}
}
