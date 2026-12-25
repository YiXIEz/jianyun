package store

import (
	"context"
	"testing"
	"time"

	"jianyun/backend/internal/model"
)

func TestSQLiteCRUDAndSearch(t *testing.T) {
	st, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	now := time.Now().UnixMilli()

	item1 := &model.Item{
		ID:        "id-1",
		Type:      model.ItemTypeText,
		Content:   "简云测试文本 alpha",
		Device:    "MacBook",
		CreatedAt: now,
	}
	item2 := &model.Item{
		ID:        "id-2",
		Type:      model.ItemTypeFile,
		FileKey:   "2026/12/doc.pdf",
		FileName:  "report.pdf",
		MimeType:  "application/pdf",
		FileSize:  1024,
		Device:    "Android",
		CreatedAt: now + 10,
	}

	if err := st.Create(ctx, item1); err != nil {
		t.Fatalf("create item1: %v", err)
	}
	if err := st.Create(ctx, item2); err != nil {
		t.Fatalf("create item2: %v", err)
	}

	// Search by content
	got, err := st.List(ctx, ListFilter{Query: "alpha"})
	if err != nil || len(got) != 1 || got[0].ID != "id-1" {
		t.Fatalf("expected 1 search result for alpha, got %+v, err=%v", got, err)
	}

	// Pin item1 and verify pinned sorts first even though item2 is newer
	if err := st.SetPinned(ctx, "id-1", true); err != nil {
		t.Fatalf("pin: %v", err)
	}
	all, err := st.List(ctx, ListFilter{Limit: 10})
	if err != nil || len(all) != 2 || all[0].ID != "id-1" || !all[0].Pinned {
		t.Fatalf("expected pinned item1 first, got %+v, err=%v", all, err)
	}

	// Delete item1
	if err := st.Delete(ctx, "id-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	remaining, err := st.List(ctx, ListFilter{Limit: 10})
	if err != nil || len(remaining) != 1 || remaining[0].ID != "id-2" {
		t.Fatalf("expected only item2 remaining, got %+v, err=%v", remaining, err)
	}
}
