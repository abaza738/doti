package app

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"doti/internal/config"
	"doti/internal/dates"
	"doti/internal/db"
	"github.com/wneessen/go-mail"
)

type Mail struct {
	To, Subject, Text, HTML string
}

type Mailer interface {
	Send(ctx context.Context, m Mail) error
}

type smtpMailer struct{ cfg *config.Config }

// NewSMTPMailer returns nil when SMTP is not configured; reminders are then off.
func NewSMTPMailer(cfg *config.Config) Mailer {
	if cfg.SMTPHost == "" {
		return nil
	}
	return &smtpMailer{cfg}
}

func (s *smtpMailer) Send(ctx context.Context, m Mail) error {
	msg := mail.NewMsg()
	if err := msg.From(s.cfg.SMTPFrom); err != nil {
		return err
	}
	if err := msg.To(m.To); err != nil {
		return err
	}
	msg.Subject(m.Subject)
	msg.SetBodyString(mail.TypeTextPlain, m.Text)
	msg.AddAlternativeString(mail.TypeTextHTML, m.HTML)
	opts := []mail.Option{mail.WithPort(s.cfg.SMTPPort), mail.WithTimeout(20 * time.Second)}
	if s.cfg.SMTPPort == 465 {
		opts = append(opts, mail.WithSSL())
	} else if s.cfg.Env == "production" {
		opts = append(opts, mail.WithTLSPortPolicy(mail.TLSMandatory))
	} else {
		opts = append(opts, mail.WithTLSPortPolicy(mail.TLSOpportunistic))
	}
	if s.cfg.SMTPUser != "" {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername(s.cfg.SMTPUser), mail.WithPassword(s.cfg.SMTPPassword))
	}
	c, err := mail.NewClient(s.cfg.SMTPHost, opts...)
	if err != nil {
		return err
	}
	return c.DialAndSendWithContext(ctx, msg)
}

// RunScheduler checks reminders every minute and purges old data daily.
func (a *App) RunScheduler(ctx context.Context) {
	minute := time.NewTicker(time.Minute)
	day := time.NewTicker(24 * time.Hour)
	defer minute.Stop()
	defer day.Stop()
	a.Purge(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-minute.C:
			if err := a.RunReminders(ctx, a.now()); err != nil {
				a.log.Error("reminders failed", "err", err)
			}
		case <-day.C:
			a.Purge(ctx)
		}
	}
}

// Purge hard-deletes rows soft-deleted over 30 days ago and dead sessions.
func (a *App) Purge(ctx context.Context) {
	for _, t := range []string{"wins", "goal_checkins", "commitments", "goals", "people", "weekly_reviews", "work_sessions", "entries"} {
		if _, err := a.pool.Exec(ctx, "delete from "+t+" where deleted_at < now() - interval '30 days'"); err != nil {
			a.log.Error("purge failed", "table", t, "err", err)
		}
	}
	if err := a.q.PurgeExpiredSessions(ctx); err != nil {
		a.log.Error("purge sessions failed", "err", err)
	}
	if _, err := a.pool.Exec(ctx, "delete from reminder_log where for_date < current_date - 60"); err != nil {
		a.log.Error("purge reminder_log failed", "err", err)
	}
	if _, err := a.pool.Exec(ctx, "delete from error_counts where day < current_date - 60"); err != nil {
		a.log.Error("purge error_counts failed", "err", err)
	}
	if _, err := a.pool.Exec(ctx, "delete from backup_runs where finished_at < now() - interval '60 days'"); err != nil {
		a.log.Error("purge backup_runs failed", "err", err)
	}
}

// RunReminders sends what is due at instant now, in each user's time zone.
// reminder_log makes each (user, kind, day) send at most once, across restarts.
func (a *App) RunReminders(ctx context.Context, now time.Time) error {
	if a.mailer == nil {
		return nil
	}
	users, err := a.q.ListReminderUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		loc := userLoc(u)
		local := now.In(loc)
		today := dates.Today(now, loc)
		mins := local.Hour()*60 + local.Minute()
		if u.ReviewReminderEnabled && int(today.Weekday()) == int(u.ReviewDay) && mins >= u.ReviewReminderTime.Minutes {
			ws := dates.WeekStart(today, int(u.WeekStart))
			rv, err := a.q.GetWeeklyReviewByWeek(ctx, db.GetWeeklyReviewByWeekParams{WeekStart: ws, UserID: u.ID})
			if err != nil && !isNoRows(err) {
				return err
			}
			if err != nil || rv.CompletedAt == nil {
				a.sendOnce(ctx, u, "review", today, func() (Mail, bool) { return a.reviewMail(u), true })
			}
		}
		if u.DigestEnabled && dates.IsWorkday(today, int(u.WeekStart)) && mins >= u.DigestTime.Minutes {
			a.sendOnce(ctx, u, "digest", today, func() (Mail, bool) {
				items, err := a.q.DigestItems(ctx, db.DigestItemsParams{UserID: u.ID, Today: today})
				if err != nil {
					a.log.Error("digest query failed", "err", err)
					return Mail{}, false
				}
				if len(items) == 0 {
					return Mail{}, false // nothing to say today; the claim stays so we check once a day
				}
				return a.digestMail(u, today, items), true
			})
		}
	}
	return nil
}

func (a *App) sendOnce(ctx context.Context, u db.User, kind string, day dates.Date, build func() (Mail, bool)) {
	key := db.ClaimReminderParams{UserID: u.ID, Kind: kind, ForDate: day}
	n, err := a.q.ClaimReminder(ctx, key)
	if err != nil || n == 0 {
		return
	}
	m, send := build()
	if !send {
		return
	}
	if err := a.mailer.Send(ctx, m); err != nil {
		a.log.Error("reminder send failed", "kind", kind, "err", err)
		// release the claim so the next minute retries
		_ = a.q.UnclaimReminder(ctx, db.UnclaimReminderParams(key))
	}
}

func mailHTML(title string, lines []string, link, linkText, unsub string) string {
	var b strings.Builder
	b.WriteString(`<div style="font-family:system-ui,sans-serif;font-size:16px;color:#111;max-width:560px">`)
	b.WriteString("<h1 style=\"font-size:20px\">" + html.EscapeString(title) + "</h1>")
	for _, l := range lines {
		b.WriteString("<p style=\"margin:4px 0\">" + html.EscapeString(l) + "</p>")
	}
	b.WriteString(`<p><a href="` + html.EscapeString(link) + `">` + html.EscapeString(linkText) + `</a></p>`)
	b.WriteString(`<p style="color:#5b6068;font-size:13px"><a style="color:#5b6068" href="` + html.EscapeString(unsub) + `">Turn off this reminder</a></p></div>`)
	return b.String()
}

func (a *App) reviewMail(u db.User) Mail {
	link := a.cfg.FrontendURL + "/review"
	unsub := a.unsubscribeURL(u.ID, "review")
	lines := []string{"Your weekly review is not done yet. It takes about ten minutes."}
	return Mail{
		To:      u.Email,
		Subject: "Time for your weekly review",
		Text:    strings.Join(lines, "\n") + "\n\nStart the review: " + link + "\n\nTurn off this reminder: " + unsub + "\n",
		HTML:    mailHTML("Time for your weekly review", lines, link, "Start the review", unsub),
	}
}

func (a *App) digestMail(u db.User, today dates.Date, items []db.DigestItemsRow) Mail {
	var lines []string
	for _, it := range items {
		when := "overdue since " + it.DueDate.String()
		if *it.DueDate == today {
			when = "due today"
		}
		if it.Direction == "i_owe" {
			lines = append(lines, fmt.Sprintf("You owe %s: %s (%s)", it.PersonName, it.Text, when))
		} else {
			lines = append(lines, fmt.Sprintf("%s owes you: %s (%s)", it.PersonName, it.Text, when))
		}
	}
	link := a.cfg.FrontendURL + "/people"
	unsub := a.unsubscribeURL(u.ID, "digest")
	return Mail{
		To:      u.Email,
		Subject: fmt.Sprintf("doti: %d item(s) need attention", len(items)),
		Text:    strings.Join(lines, "\n") + "\n\nOpen doti: " + link + "\n\nTurn off this reminder: " + unsub + "\n",
		HTML:    mailHTML("Due today or overdue", lines, link, "Open doti", unsub),
	}
}

func (a *App) sendTestEmail(w http.ResponseWriter, r *http.Request) error {
	if a.mailer == nil {
		return errConflict("Email is not configured on the server.")
	}
	u := currentUser(r)
	link := a.cfg.FrontendURL + "/settings"
	lines := []string{"This is a test email from doti. Reminders will look like this."}
	err := a.mailer.Send(r.Context(), Mail{
		To: u.Email, Subject: "doti test email",
		Text: lines[0] + "\n\n" + link + "\n",
		HTML: mailHTML("Test email", lines, link, "Open settings", a.unsubscribeURL(u.ID, "digest")),
	})
	if err != nil {
		a.log.Warn("test email failed", "err", err)
		return &apiError{Status: 502, Code: "email_failed", Message: "Could not send the email. Check the SMTP settings."}
	}
	return noContent(w)
}
