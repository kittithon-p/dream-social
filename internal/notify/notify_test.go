package notify

import (
	"encoding/json"
	"testing"

	"github.com/kittithon-p/dream-social/internal/store"
)

func TestLocalizedReadsTheReadersLanguageAndKeepsStoredText(t *testing.T) {
	row := store.Notification{Title: "เดิม", Body: "ข้อความเดิม", Data: json.RawMessage(`{}`)}
	if title, body := localized(row, "en", "UTC"); title != "เดิม" || body != "ข้อความเดิม" {
		t.Fatalf("a row without a code must show its stored text: %s / %s", title, body)
	}
	row.Data = json.RawMessage(`{"code":"approval_decided.rejected","params":{"title":"","comment":"too long"}}`)
	title, body := localized(row, "th", "Asia/Bangkok")
	if title != "ผลการอนุมัติ: ถูกปฏิเสธ" || body != "โพสต์ \"(ไม่มีชื่อ)\" ถูกปฏิเสธ\nความเห็น: too long" {
		t.Fatalf("th = %s / %s", title, body)
	}
	if _, body := localized(row, "de", "UTC"); body != "\"(untitled)\" was rejected.\nComment: too long" {
		t.Fatalf("a language without a catalogue falls back to English: %s", body)
	}
	row.Data = json.RawMessage(`{"code":"from_a_newer_version","params":{}}`)
	if title, _ := localized(row, "en", "UTC"); title != "เดิม" {
		t.Fatal("an unknown code must show the stored text")
	}
}
