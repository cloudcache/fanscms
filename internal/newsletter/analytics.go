package newsletter

import "time"

type GrowthPoint struct {
	Date string `json:"date"`
	New  int64  `json:"new"`
}

type SourceCount struct {
	Source string `json:"source"`
	Count  int64  `json:"count"`
}

type PlanCount struct {
	PlanName string `json:"plan_name"`
	Count    int64  `json:"count"`
}

type StatusCount struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
}

type NewsletterAnalytics struct {
	Sent          int64   `json:"sent"`
	Opened        int64   `json:"opened"`
	OpenRate      float64 `json:"open_rate"`
	CampaignsSent int64   `json:"campaigns_sent"`
}

// MemberAnalytics aggregates member growth, attribution, plans and newsletter opens.
type MemberAnalytics struct {
	Days          int                 `json:"days"`
	TotalMembers  int64               `json:"total_members"`
	ActiveMembers int64               `json:"active_members"`
	NewMembers    int64               `json:"new_members"`
	Growth        []GrowthPoint       `json:"growth"`
	Attribution   []SourceCount       `json:"attribution"`
	Plans         []PlanCount         `json:"plans"`
	Statuses      []StatusCount       `json:"statuses"`
	Newsletter    NewsletterAnalytics `json:"newsletter"`
}

func (s *Service) MemberAnalytics(tenantID uint64, days int) (*MemberAnalytics, error) {
	if days < 1 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	since := time.Now().AddDate(0, 0, -days)
	out := &MemberAnalytics{Days: days}

	s.db.Raw(`SELECT COUNT(DISTINCT vs.user_id) FROM visitor_subscriptions vs
		JOIN users u ON u.id = vs.user_id WHERE vs.tenant_id = ? AND u.deleted_at IS NULL`, tenantID).Scan(&out.TotalMembers)
	s.db.Raw(`SELECT COUNT(DISTINCT vs.user_id) FROM visitor_subscriptions vs
		JOIN users u ON u.id = vs.user_id
		WHERE vs.tenant_id = ? AND u.deleted_at IS NULL
		  AND vs.status IN ('active','trialing','grace_period','past_due')`, tenantID).Scan(&out.ActiveMembers)
	s.db.Raw(`SELECT COUNT(DISTINCT vs.user_id) FROM visitor_subscriptions vs
		JOIN users u ON u.id = vs.user_id
		WHERE vs.tenant_id = ? AND u.deleted_at IS NULL AND vs.created_at >= ?`, tenantID, since).Scan(&out.NewMembers)

	var growth []GrowthPoint
	s.db.Raw(`SELECT DATE(vs.created_at) AS date, COUNT(DISTINCT vs.user_id) AS new
		FROM visitor_subscriptions vs JOIN users u ON u.id = vs.user_id
		WHERE vs.tenant_id = ? AND vs.created_at >= ? AND u.deleted_at IS NULL
		GROUP BY DATE(vs.created_at) ORDER BY date ASC`, tenantID, since).Scan(&growth)
	out.Growth = growth

	var attribution []SourceCount
	s.db.Raw(`SELECT COALESCE(NULLIF(vs.source,''),'unknown') AS source, COUNT(*) AS count
		FROM visitor_subscriptions vs
		WHERE vs.id IN (
			SELECT MIN(id) FROM visitor_subscriptions WHERE tenant_id = ? GROUP BY user_id
		) GROUP BY source ORDER BY count DESC`, tenantID).Scan(&attribution)
	out.Attribution = attribution

	var plans []PlanCount
	s.db.Raw(`SELECT COALESCE(vp.name,'未知') AS plan_name, COUNT(DISTINCT vs.user_id) AS count
		FROM visitor_subscriptions vs
		LEFT JOIN visitor_plans vp ON vp.id = vs.plan_id
		JOIN users u ON u.id = vs.user_id
		WHERE vs.tenant_id = ? AND u.deleted_at IS NULL
		  AND vs.status IN ('active','trialing','grace_period','past_due')
		GROUP BY vp.id, vp.name ORDER BY count DESC`, tenantID).Scan(&plans)
	out.Plans = plans

	var statuses []StatusCount
	s.db.Raw(`SELECT vs.status AS status, COUNT(DISTINCT vs.user_id) AS count
		FROM visitor_subscriptions vs JOIN users u ON u.id = vs.user_id
		WHERE vs.tenant_id = ? AND u.deleted_at IS NULL
		GROUP BY vs.status ORDER BY count DESC`, tenantID).Scan(&statuses)
	out.Statuses = statuses

	var sent, opened int64
	s.db.Raw(`SELECT COUNT(*) FROM newsletter_deliveries
		WHERE tenant_id = ? AND status = 'sent' AND sent_at >= ?`, tenantID, since).Scan(&sent)
	s.db.Raw(`SELECT COUNT(*) FROM newsletter_deliveries
		WHERE tenant_id = ? AND status = 'sent' AND opened_at IS NOT NULL AND sent_at >= ?`, tenantID, since).Scan(&opened)
	var campaignsSent int64
	s.db.Model(&NewsletterCampaign{}).Where("tenant_id = ? AND status = ? AND sent_at >= ?", tenantID, "sent", since).Count(&campaignsSent)
	out.Newsletter = NewsletterAnalytics{Sent: sent, Opened: opened, CampaignsSent: campaignsSent}
	if sent > 0 {
		out.Newsletter.OpenRate = float64(opened) / float64(sent)
	}
	return out, nil
}
