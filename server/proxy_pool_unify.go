package server

import (
	"errors"

	"github.com/Autumn-27/artex/db"
)

// EnableForkProxyPool switches the global egress proxy to the dynamic IP pool.
// The manager lock covers snapshotting the previous owner, the database
// transaction and applying the new value, so it cannot interleave with an
// upstream candidate activation or a manual proxy write.
func (m *Manager) EnableForkProxyPool(p *db.ProxyPool) (globalProxyApply, error) {
	if m == nil || m.pg == nil || p == nil {
		return globalProxyApply{}, errors.New("proxy pool storage unavailable")
	}
	m.globalProxyMu.Lock()
	defer m.globalProxyMu.Unlock()
	cur := m.GlobalProxy()
	capture := cur != db.ProxyPoolURL()
	if err := m.pg.EnableForkProxyPool(p, cur, capture); err != nil {
		return globalProxyApply{}, err
	}
	return m.applyGlobalProxy(db.ProxyPoolURL()), nil
}

// DisableForkProxyPool releases the dynamic pool's ownership of global_proxy.
// If another owner (manual proxy or upstream candidate) replaced it meanwhile,
// that newer value is preserved; otherwise the previous owner is restored in
// the same database transaction as the dynamic pool's disabled marker.
func (m *Manager) DisableForkProxyPool() (restored string, applied *globalProxyApply, err error) {
	if m == nil || m.pg == nil {
		return "", nil, errors.New("proxy pool storage unavailable")
	}
	m.globalProxyMu.Lock()
	defer m.globalProxyMu.Unlock()
	restore := m.GlobalProxy() == db.ProxyPoolURL()
	restored, changed, err := m.pg.DisableForkProxyPool(restore)
	if err != nil {
		return "", nil, err
	}
	if changed {
		st := m.applyGlobalProxy(restored)
		applied = &st
	}
	return restored, applied, nil
}
