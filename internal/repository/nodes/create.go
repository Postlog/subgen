package nodes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dberr"
)

// Create inserts a node and its inbounds.
func (r *Repository) Create(ctx context.Context, n entity.Node) (int64, error) {
	if n.Token == "" {
		return 0, errors.New("token is required")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `INSERT INTO nodes(name,vpn_host,panel_base_url,panel_base_path,token,created_at) VALUES(?,?,?,?,?,?)`,
		n.Name, n.VPNHost, n.PanelBaseURL, n.PanelBasePath, n.Token, time.Now().Unix())
	if err != nil {
		if dberr.IsUniqueViolation(err) {
			return 0, entity.ErrNodeNameTaken
		}

		return 0, err
	}

	id, _ := res.LastInsertId()
	if err := insertInbounds(ctx, tx, id, n.Inbounds); err != nil {
		return 0, err
	}

	if err := checkInboundNameConflicts(ctx, tx, id); err != nil {
		return 0, err
	}

	if err := replaceNodeProxies(ctx, tx, id, n.ProxyIDs); err != nil {
		return 0, err
	}

	return id, tx.Commit()
}

func insertInbounds(ctx context.Context, tx *sql.Tx, nodeID int64, inbounds []entity.Inbound) error {
	for _, in := range inbounds {
		if in.Name == "" || in.Port == 0 {
			continue
		}

		kind, settings := inboundKindSettings(in)

		if _, err := tx.ExecContext(ctx, `INSERT INTO node_inbounds(node_id,name,inbound_port,public_port,kind,settings,udp) VALUES(?,?,?,?,?,?,COALESCE(?,1))`,
			nodeID, in.Name, in.Port, nullablePort(in.PublicPort), kind, settings, in.UDP); err != nil {
			if dberr.IsUniqueViolation(err) {
				return entity.ErrInboundDuplicate
			}

			return err
		}
	}

	return nil
}

func nullablePort(p int) any {
	if p > 0 {
		return p
	}

	return nil
}

// Check after the node write so renaming or adding a fleet inbound cannot invalidate
// an existing config that uses its fleet name alongside a custom proxy name.
func checkInboundNameConflicts(ctx context.Context, tx *sql.Tx, nodeID int64) error {
	var conflict bool

	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mihomo_inbound_name_conflicts WHERE node_id=?)`, nodeID).Scan(&conflict)
	if err != nil {
		return fmt.Errorf("tx.QueryRowContext: %w", err)
	}

	if conflict {
		return entity.ErrInboundDuplicate
	}

	return nil
}
