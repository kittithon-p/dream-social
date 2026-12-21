package mail

import (
	"fmt"
	"time"
)

// PasswordReset renders the password-reset e-mail in the user's locale.
func PasswordReset(locale, name, link string, ttl time.Duration) (subject, body string) {
	mins := int(ttl.Minutes())
	if locale == "en" {
		return "Reset your Dream Social password", fmt.Sprintf("Hi %s,\n\nUse the link below to set a new password. It expires in %d minutes and works once.\n\n%s\n\nIf you did not request this, ignore this e-mail; your password stays unchanged.\n\n— Dream Social", name, mins, link)
	}
	return "ตั้งรหัสผ่านใหม่สำหรับ Dream Social", fmt.Sprintf("สวัสดีคุณ %s\n\nกดลิงก์ด้านล่างเพื่อตั้งรหัสผ่านใหม่ ลิงก์ใช้ได้ครั้งเดียวและหมดอายุใน %d นาที\n\n%s\n\nหากคุณไม่ได้ขอเปลี่ยนรหัสผ่าน ไม่ต้องดำเนินการใด ๆ รหัสผ่านเดิมยังใช้งานได้ตามปกติ\n\n— Dream Social", name, mins, link)
}

// Invitation renders a workspace invitation.
func Invitation(locale, inviter, workspace, role, link string, ttl time.Duration) (subject, body string) {
	days := int(ttl.Hours() / 24)
	if locale == "en" {
		return "You are invited to " + workspace + " on Dream Social", fmt.Sprintf("%s invited you to join %s as %s.\n\nAccept the invitation (valid for %d days):\n%s\n\n— Dream Social", inviter, workspace, role, days, link)
	}
	return "คำเชิญเข้าร่วม " + workspace + " บน Dream Social", fmt.Sprintf("คุณ %s เชิญคุณเข้าร่วม %s ในบทบาท %s\n\nกดลิงก์เพื่อตอบรับคำเชิญ (ใช้ได้ %d วัน):\n%s\n\n— Dream Social", inviter, workspace, role, days, link)
}

// SecurityNotice renders a short security notification (password changed, 2FA disabled, ...).
func SecurityNotice(locale, name, eventTH, eventEN string, at time.Time, tz *time.Location) (subject, body string) {
	ts := at.In(tz).Format("2006-01-02 15:04 MST")
	if locale == "en" {
		return "Security alert: " + eventEN, fmt.Sprintf("Hi %s,\n\n%s on %s.\nIf this was not you, reset your password immediately and contact your workspace owner.\n\n— Dream Social", name, eventEN, ts)
	}
	return "แจ้งเตือนความปลอดภัย: " + eventTH, fmt.Sprintf("สวัสดีคุณ %s\n\nมีการ%s เมื่อ %s\nหากไม่ใช่คุณ กรุณาตั้งรหัสผ่านใหม่ทันทีและแจ้งเจ้าของ Workspace\n\n— Dream Social", name, eventTH, ts)
}
