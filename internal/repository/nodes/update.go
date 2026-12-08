package nodes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dberr"
)

// Update updates a node. The token is replaced only when setToken is true — the
// row's columns (token included) are written in a single UPDATE: when setToken is
// false the COALESCE keeps the existing token.
func (r *Repository) Update(ctx context.Context, id int64, n entity.Node, setToken bool) error {
	var token any // nil → COALESCE keeps the stored token

	if setToken {
		if n.Token == "" {
			return errors.New("token is empty")
		}

		token = n.Token
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE nodes SET name=?,vpn_host=?,panel_base_url=?,panel_base_path=?,token=COALESCE(?,token) WHERE id=?`,
		n.Name, n.VPNHost, n.PanelBaseURL, n.PanelBasePath, token, id); err != nil {
		if dberr.IsUniqueViolation(err) {
			return entity.ErrNodeNameTaken
		}

		return err
	}
	// Inbounds are diffed by node_inbounds.id (the UI sends it back for existing
	// inbounds): id>0 is updated in place so the id stays stable across a port/name
	// change (user connections reference it); id==0 is a new inbound. Inbounds no
	// longer present are deleted first — that DELETE is RESTRICTed by user_connections
	// / mihomo, so it fails with a FOREIGN KEY violation if a removed inbound is still
	// referenced, surfaced as entity.ErrInboundReferenced.
	keep := make([]int64, 0, len(n.Inbounds))

	for _, in := range n.Inbounds {
		if in.Name != "" && in.Port != 0 && in.ID > 0 {
			keep = append(keep, in.ID)
		}
	}

	if err := deleteInboundsExcept(ctx, tx, id, keep); err != nil {
		if dberr.IsForeignKeyViolation(err) {
			return entity.ErrInboundReferenced
		}

		return err
	}

	for _, in := range n.Inbounds {
		if in.Name == "" || in.Port == 0 {
			continue
		}

		if in.ID > 0 && in.IsHysteria2() && in.Hysteria2 != nil {
			settings, err := resolveHysteria2Passwords(ctx, tx, id, in.ID, *in.Hysteria2)
			if err != nil {
				return err
			}

			in.Hysteria2 = &settings
		}

		kind, settings := inboundKindSettings(in)

		if in.ID > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE node_inbounds SET name=?,inbound_port=?,public_port=?,kind=?4,
                settings=CASE WHEN kind=?4 AND kind=?6 THEN COALESCE(?5,settings) ELSE ?5 END,udp=COALESCE(?7,udp) WHERE id=?8 AND node_id=?9`,
				in.Name, in.Port, nullablePort(in.PublicPort), kind, settings, entity.InboundKindVLESS, in.UDP, in.ID, id); err != nil {
				if dberr.IsUniqueViolation(err) {
					return entity.ErrInboundDuplicate
				}

				return err
			}

			continue
		}

		if _, err := tx.ExecContext(ctx, `INSERT INTO node_inbounds(node_id,name,inbound_port,public_port,kind,settings,udp) VALUES(?,?,?,?,?,?,COALESCE(?,1))`,
			id, in.Name, in.Port, nullablePort(in.PublicPort), kind, settings, in.UDP); err != nil {
			if dberr.IsUniqueViolation(err) {
				return entity.ErrInboundDuplicate
			}

			return err
		}
	}

	if err := checkInboundNameConflicts(ctx, tx, id); err != nil {
		return err
	}

	if err := replaceNodeProxies(ctx, tx, id, n.ProxyIDs); err != nil {
		return err
	}

	return tx.Commit()
}

// Read under the node update's write lock so a concurrent rotation cannot be undone
// by an edit that leaves either password blank.
func resolveHysteria2Passwords(ctx context.Context, tx *sql.Tx, nodeID, inboundID int64, h entity.Hysteria2Settings) (entity.Hysteria2Settings, error) {
	if h.Password != "" && (h.Obfs == "" || h.ObfsPassword != "") {
		return h, nil
	}

	var stored sql.NullString

	err := tx.QueryRowContext(ctx, `SELECT settings FROM node_inbounds WHERE node_id=? AND id=? AND kind=?`,
		nodeID, inboundID, entity.InboundKindHysteria2).Scan(&stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return h, fmt.Errorf("tx.QueryRowContext: %w", err)
	}

	var previous hysteria2SettingsDTO

	if stored.Valid {
		if err := json.Unmarshal([]byte(stored.String), &previous); err != nil {
			return h, fmt.Errorf("json.Unmarshal: %w", err)
		}
	}

	if h.Password == "" {
		h.Password = previous.Password
		if h.Password == "" {
			return h, entity.ErrValidationHysteria2Pass
		}
	}

	if h.Obfs != "" && h.ObfsPassword == "" {
		h.ObfsPassword = previous.ObfsPassword
		if h.ObfsPassword == "" {
			return h, entity.ErrValidationHysteria2Obfs
		}
	}

	return h, nil
}

// deleteInboundsExcept removes the node's inbounds whose id is not in keep. The FK
// from user_connections is RESTRICTed, so this fails if a removed inbound still has
// connections. The keep set is passed as a JSON array and expanded DB-side by
// json_each — a single bound placeholder, no string-built SQL.
func deleteInboundsExcept(ctx context.Context, tx *sql.Tx, nodeID int64, keep []int64) error {
	if len(keep) == 0 {
		_, err := tx.ExecContext(ctx, `DELETE FROM node_inbounds WHERE node_id=?`, nodeID)

		return err
	}

	keepJSON, _ := json.Marshal(keep)

	_, err := tx.ExecContext(ctx,
		`DELETE FROM node_inbounds WHERE node_id=? AND id NOT IN (SELECT value FROM json_each(?))`,
		nodeID, string(keepJSON))

	return err
}
