package server

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/guard"
	"github.com/golang-jwt/jwt/v5"
)

// settings key for the RoE scope-enforcement mode: "off" | "warn" (default) | "strict".
const settingRoEEnforcement = "roe_enforcement"

const (
	roeModeOff    = "off"
	roeModeWarn   = "warn"
	roeModeStrict = "strict"
)

// payoutAnalystAgentKey is the built-in sub-agent that analyses payout flows.
const payoutAnalystAgentKey = "payout_analyst"

// normalizeRoEMode collapses any input into one of the three modes (empty or
// unknown becomes warn, matching guard.RoEConfig's default).
func normalizeRoEMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case roeModeOff:
		return roeModeOff
	case roeModeStrict:
		return roeModeStrict
	default:
		return roeModeWarn
	}
}

// roeEnforcementValue reports the effective value for the UI: when the row was
// never written it must still read "warn", otherwise the selector renders empty.
func roeEnforcementValue(pg *db.DB) string {
	v, _, _ := pg.GetSetting(settingRoEEnforcement)
	return normalizeRoEMode(v)
}

// agentGuard returns a fresh guard wired with the manager's interceptor plus the
// process-wide RoE / egress / IP-ban hooks, used for chat conversations and for
// the planner / main agent.
func (s *Server) agentGuard() *guard.Guard {
	g := guard.NewWithInterceptor(s.m.interceptor)
	g.SetRoE(newRoEConfig(s.m.pg))
	if s.m.egress != nil {
		g.SetEgress(s.m.egress)
	}
	if h := s.makeBanHandler(); h != nil {
		g.SetBanHandler(h)
	}
	return g
}

// newRoEConfig builds the guard RoE wiring backed by pg: the mode comes from the
// roe_enforcement setting, scope rules are read from task_scope per call so an
// add_task_scope takes effect immediately (the guard caches nothing but a short TTL).
func newRoEConfig(pg *db.DB) guard.RoEConfig {
	return guard.RoEConfig{
		Mode: func() string {
			v, _, _ := pg.GetSetting(settingRoEEnforcement)
			return v
		},
		Scope: func(taskID int64) []guard.ScopeRule {
			rows, err := pg.Assets().TaskScopeExpanded(taskID)
			if err != nil {
				rows, err = pg.Assets().ListTaskScope(taskID)
			}
			if err != nil {
				return nil
			}
			return scopeRulesFromRows(rows)
		},
		TaskIDOf: func(ctx context.Context) int64 {
			return agent.RunInfoFrom(ctx).TaskID
		},
	}
}

// scopeRulesFromRows normalizes db task_scope rows into guard scope rules:
// root_domain/subdomain → domain; ip/cidr → cidr; icp as-is; keyword is kept so
// the matcher knows rules exist but cannot judge them (ask instead of allow).
func scopeRulesFromRows(rows []db.TaskScope) []guard.ScopeRule {
	out := make([]guard.ScopeRule, 0, len(rows))
	for _, r := range rows {
		switch r.Kind {
		case "root_domain", "subdomain":
			if r.Domain != "" {
				out = append(out, guard.ScopeRule{Kind: "domain", Value: r.Domain})
			}
		case "ip", "cidr":
			if r.Net != "" {
				out = append(out, guard.ScopeRule{Kind: "cidr", Value: r.Net})
			}
		case "icp":
			if r.Value != "" {
				out = append(out, guard.ScopeRule{Kind: "icp", Value: r.Value})
			}
		case "keyword":
			if r.Value != "" {
				out = append(out, guard.ScopeRule{Kind: "keyword", Value: r.Value})
			}
		}
	}
	return out
}

// accessClaims is the minimal claim view the internal C2 / intranet endpoints need.
type accessClaims struct {
	Subject string
}

var errAccessTokenInvalid = errors.New("invalid access token")

// parseAccessToken validates an HS256 token and exposes its subject. It is the
// thin adapter the migrated private-fork endpoints call; signing and expiry are
// still enforced by parseVerifiedJWT.
func parseAccessToken(tokenStr string, key []byte) (*accessClaims, error) {
	tok := parseVerifiedJWT(tokenStr, key)
	if tok == nil {
		return nil, errAccessTokenInvalid
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errAccessTokenInvalid
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		sub, _ = claims["username"].(string)
	}
	return &accessClaims{Subject: sub}, nil
}

// cancelTaskExperts cancels every running expert conversation bound to taskID
// (triggered exploit/cloud/avevasion runs). Those runs live in their own
// conversations with their own cancel funcs, so cancelling the task execution
// alone never reaches them.
func (s *Server) cancelTaskExperts(taskID string, cause error) {
	_ = cause
	if s.m == nil || s.m.pg == nil {
		return
	}
	n, err := strconv.ParseInt(strings.TrimSpace(taskID), 10, 64)
	if err != nil || n <= 0 {
		return
	}
	runs, err := s.m.pg.ListTaskExpertRuns(n)
	if err != nil {
		return
	}
	cancelled := 0
	for _, r := range runs {
		s.cancelConversation(r.ID)
		cancelled++
	}
	if cancelled > 0 {
		s.pausedExpertsMu.Lock()
		if s.pausedExperts == nil {
			s.pausedExperts = map[string]int{}
		}
		s.pausedExperts[strings.TrimSpace(taskID)] = cancelled
		s.pausedExpertsMu.Unlock()
	}
}
