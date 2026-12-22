package tcas

import (
	"fmt"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/store"
)

var thaiMonths = [...]string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}

// ThaiDate renders a date like "31 ม.ค. 2570" (Buddhist era).
func ThaiDate(t time.Time) string {
	t = t.In(Bangkok)
	return fmt.Sprintf("%d %s %d", t.Day(), thaiMonths[t.Month()-1], t.Year()+543)
}

func thaiWhen(day time.Time, at *time.Duration) string {
	s := ThaiDate(day)
	if at != nil {
		s += fmt.Sprintf(" เวลา %02d:%02d น.", int(at.Hours()), int(at.Minutes())%60)
	}
	return s
}

// defaultTemplates hold no facts of their own: everything specific comes from the verified record. A brand can
// override one with a content template named "tcas:<offset>".
var defaultTemplates = map[string]string{
	OffsetArticle: "📢 ประกาศรับสมัคร TCAS{{year}} {{round}}\n{{target}}\nปิดรับสมัคร: {{deadline_th}}",
	OffsetOpen3d:  "⏳ อีก 3 วันเปิดรับสมัคร TCAS{{year}} {{round}}\n{{target}}\nเปิดรับสมัคร: {{open_th}}",
	OffsetOpenDay: "📝 เปิดรับสมัครแล้ว TCAS{{year}} {{round}}\n{{target}}\nปิดรับสมัคร: {{deadline_th}}",
	OffsetClose7d: "⏰ อีก 7 วันปิดรับสมัคร TCAS{{year}} {{round}}\n{{target}}\nปิดรับสมัคร: {{deadline_th}}",
	OffsetClose3d: "⏰ อีก 3 วันปิดรับสมัคร TCAS{{year}} {{round}}\n{{target}}\nปิดรับสมัคร: {{deadline_th}}",
	OffsetClose1d: "🔔 พรุ่งนี้ปิดรับสมัคร TCAS{{year}} {{round}}\n{{target}}\nปิดรับสมัคร: {{deadline_th}}",
	OffsetLastDay: "🚨 วันนี้วันสุดท้ายของการสมัคร TCAS{{year}} {{round}}\n{{target}}\nปิดรับสมัคร: {{deadline_th}}",
}

const linkLines = "\nประกาศ: {{announcement_url}}"

func render(tmpl string, p store.TcasProgram, w Window) string {
	round := "รอบ " + p.TcasRound
	if p.TcasRound == "other" {
		round = ""
	}
	target := strings.Join(strings.Fields(p.University+" "+p.Faculty+" "+p.Program), " ")
	open := ""
	if w.StartsOn != nil {
		open = thaiWhen(*w.StartsOn, w.StartTime)
	}
	article := ""
	if p.ArticleUrl != nil {
		article = *p.ArticleUrl
	}
	return strings.TrimSpace(strings.NewReplacer("{{year}}", fmt.Sprint(p.TcasYear%100), "{{round}}", round, "{{target}}", target,
		"{{university}}", p.University, "{{faculty}}", p.Faculty, "{{program}}", p.Program, "{{open_th}}", open,
		"{{deadline_th}}", thaiWhen(w.EndsOn, w.EndTime), "{{announcement_url}}", p.AnnouncementUrl, "{{article_url}}", article).Replace(tmpl))
}
