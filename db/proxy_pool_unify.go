package db

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// writeSettingTx upserts one setting inside an existing transaction using the
// same sealing rules as DB.SetSetting.
func writeSettingTx(tx *sql.Tx, key, value string) error {
	sealed, err := sealSetting(key, value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(insertSettings+"($1, $2)"+updateSettings, key, sealed)
	return err
}

func readForkPoolTx(tx *sql.Tx) (*ProxyPool, error) {
	var raw string
	err := tx.QueryRow(`SELECT value FROM settings WHERE key=$1`, proxyPoolKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return &ProxyPool{}, nil
	}
	if err != nil {
		return nil, err
	}
	var p ProxyPool
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			return &ProxyPool{}, nil
		}
	}
	return &p, nil
}

// EnableForkProxyPool makes the dynamic IP pool the global egress proxy in one
// transaction: it snapshots the previously active upstream candidate (if any),
// deactivates candidates, persists the fork pool state and writes global_proxy.
// capturePrev is false when the dynamic pool already owned global_proxy, so a
// second enable must not replace the remembered original proxy.
func (d *DB) EnableForkProxyPool(p *ProxyPool, prevProxy string, capturePrev bool) error {
	p.Enabled = true
	return d.proxyPoolTx(func(tx *sql.Tx) error {
		if capturePrev {
			p.PrevProxy = prevProxy
			var id int64
			err := tx.QueryRow(`SELECT id FROM proxy_pool WHERE active`).Scan(&id)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			p.PrevProxyEntryID = id
		}
		raw, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE proxy_pool SET active=false WHERE active`); err != nil {
			return err
		}
		if err := writeSettingTx(tx, proxyPoolKey, string(raw)); err != nil {
			return err
		}
		return writeGlobalProxy(tx, ProxyPoolURL())
	})
}

// DisableForkProxyPool updates the stored fork pool state. When restoreGlobal
// is true (the dynamic pool still owns global_proxy), it restores the previous
// upstream candidate as active, or falls back to the previously saved manual /
// direct value. All database changes commit together. changed reports whether
// global_proxy was written and must be applied in memory by the caller.
func (d *DB) DisableForkProxyPool(restoreGlobal bool) (restored string, changed bool, err error) {
	err = d.proxyPoolTx(func(tx *sql.Tx) error {
		p, err := readForkPoolTx(tx)
		if err != nil {
			return err
		}
		prevID := p.PrevProxyEntryID
		prevValue := p.PrevProxy
		p.Enabled = false
		p.FailCount = 0
		p.PrevProxy = ""
		p.PrevProxyEntryID = 0

		restored = ""
		if restoreGlobal {
			if prevID > 0 {
				e, scanErr := scanProxyPoolEntry(tx.QueryRow(`SELECT `+proxyPoolCols+` FROM proxy_pool WHERE id=$1`, prevID))
				if scanErr == nil && e.Enabled {
					if _, err := tx.Exec(`UPDATE proxy_pool SET active=false WHERE active`); err != nil {
						return err
					}
					if _, err := tx.Exec(`UPDATE proxy_pool SET active=true WHERE id=$1`, prevID); err != nil {
						return err
					}
					restored = e.Address
				}
				// A candidate that was deleted or disabled while the dynamic
				// pool owned egress is intentionally not restored; fall back
				// to direct instead of reviving a dead credential.
			} else {
				restored = prevValue
			}
			if err := writeGlobalProxy(tx, restored); err != nil {
				return err
			}
			changed = true
		}
		raw, err := json.Marshal(p)
		if err != nil {
			return err
		}
		return writeSettingTx(tx, proxyPoolKey, string(raw))
	})
	return restored, changed, err
}
