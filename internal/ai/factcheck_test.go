package ai

import (
	"reflect"
	"testing"
)

func TestCheckFacts(t *testing.T) {
	source := []string{"เปิดรับสมัคร 10-31 มกราคม 2570 เวลา 16.30 น. รับ 1,200 คน", "https://www.example.ac.th/tcas/2570"}
	for name, c := range map[string]struct {
		out  string
		want []Issue
	}{
		"same facts, other spellings": {"ปิดรับ ๓๑ ม.ค. ๗๐ เวลา 16:30 รับ 1200 คน ปี 2570 ดู example.ac.th/tcas/2570/", nil},
		"christian era":               {"by 31 January 2027", nil},
		"iso and slash":               {"2027-01-10 ถึง 31/01/2570", nil},
		"without year":                {"วันสุดท้าย 31 มกรา", nil},
		"wrong day":                   {"ปิดรับ 25 ม.ค. 2570", []Issue{{IssueDate, "25 ม.ค. 2570"}}},
		"wrong year":                  {"ปิดรับ 31 ม.ค. 2571", []Issue{{IssueDate, "31 ม.ค. 2571"}}},
		"wrong month":                 {"31 ก.พ.", []Issue{{IssueDate, "31 ก.พ."}}},
		"invented fee":                {"ค่าสมัคร 300 บาท", []Issue{{IssueNumber, "300"}}},
		"invented time":               {"ก่อน 23:59 น.", []Issue{{IssueTime, "23:59 น."}}},
		"invented hour":               {"ก่อน 18 น.", []Issue{{IssueTime, "18 น."}}},
		"invented url":                {"สมัครที่ https://evil.example.com/x", []Issue{{IssueURL, "https://evil.example.com/x"}}},
		"other path":                  {"example.ac.th/apply", []Issue{{IssueURL, "example.ac.th/apply"}}},
		"english verb may":            {"You may apply now", nil},
		"month first":                 {"Apply by January 31, 2027", nil},
		"month first wrong day":       {"Apply by January 27", []Issue{{IssueDate, "January 27"}}},
		"wrong half of the day":       {"until 4:30 AM", []Issue{{IssueTime, "4:30 AM"}}},
		"same time in pm":             {"until 4:30 p.m.", nil},
		"short link":                  {"bit.ly/free-seat", []Issue{{IssueURL, "bit.ly/free-seat"}}},
		"unusual domain":              {"visit fake.app", []Issue{{IssueURL, "fake.app"}}},
		"abbreviation":                {"bring documents, e.g. a card", nil},
		"numbered list":               {"1. อ่านประกาศ\n2) สมัคร", nil},
		"fullwidth digits, same":      {"รับ １２００ คน", nil},
		"fullwidth digits, wrong":     {"รับ ３００ คน", []Issue{{IssueNumber, "300"}}},
		"arabic digits, wrong":        {"رسوم ٣٠٠", []Issue{{IssueNumber, "300"}}},
		"devanagari digits, wrong":    {"शुल्क ३००", []Issue{{IssueNumber, "300"}}},
		"arabic thousands, same":      {"يقبل ١٬٢٠٠", nil},
		"arabic thousands, wrong":     {"يقبل ٣٬٥٠٠", []Issue{{IssueNumber, "3,500"}}},
	} {
		if got := CheckFacts(c.out, source); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	if got := CheckFacts("31 ม.ค. 2570", []string{"ปิดรับ 31 ม.ค."}); len(got) != 1 {
		t.Errorf("a year the source lacks must be flagged: %+v", got)
	}
	// The Arabic decimal and thousands separators read as the ones the source was written with.
	for out, src := range map[string]string{"٣٬٠٠٠": "3,000", "٣٫٥": "3.5"} {
		if got := CheckFacts(out, []string{src}); len(got) != 0 {
			t.Errorf("%s for %s: %+v", out, src, got)
		}
	}
	if got := CheckFacts("٣٬٥٠٠", []string{"3,000"}); !reflect.DeepEqual(got, []Issue{{IssueNumber, "3,500"}}) {
		t.Errorf("another figure: %+v", got)
	}
	if got := CheckForbidden("การันตีติดแน่นอน", []string{"การันตี", ""}); len(got) != 1 {
		t.Errorf("forbidden = %+v", got)
	}
}
