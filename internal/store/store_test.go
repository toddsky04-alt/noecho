package store

import (
	"testing"
)

func TestStoreSaveLoadReset(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)

	st, err := s.Load("/tmp/my-repo", "sess-1")
	if err != nil {
		t.Fatalf("initial load failed: %v", err)
	}
	if st.Turn != 0 {
		t.Fatalf("expected fresh turn 0, got %d", st.Turn)
	}

	st.AddEvent(LedgerEvent{Kind: "run", Key: "pytest", RawTokens: 2000, EmittedTokens: 200})
	if err := s.Save(st); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	loaded, err := s.Load("/tmp/my-repo", "sess-1")
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if loaded.Turn != 1 || len(loaded.Events) != 1 || loaded.Events[0].SavedTokens != 1800 {
		t.Fatalf("unexpected reloaded state: %+v", loaded)
	}

	if err := s.Reset("/tmp/my-repo", "sess-1"); err != nil {
		t.Fatalf("reset failed: %v", err)
	}
	after, err := s.Load("/tmp/my-repo", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if after.Turn != 0 {
		t.Fatalf("expected reset session turn 0, got %d", after.Turn)
	}
}
