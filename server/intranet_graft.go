package server

import (
	"github.com/Autumn-27/artex/agent"
)

// settingWebUAPool is the settings key holding the client UA pool as a JSON
// string array. Re-read on every run, so editing the pool takes effect at once.
const settingWebUAPool = "web_ua_pool"

// uaForTask returns the task-stable client UA (honeypot self-protection). The
// pool comes from settings on every run; a missing DB falls back to the default.
func (s *Server) uaForTask(taskID int64) string {
	if s.m == nil || s.m.pg == nil {
		return agent.PickUA(nil, taskID)
	}
	raw, _, err := s.m.pg.GetSetting(settingWebUAPool)
	if err != nil {
		raw = ""
	}
	return agent.PickUA(agent.UAPoolFromSetting(raw), taskID)
}
