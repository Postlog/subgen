package nodes

import "context"

// InboundUserCounts returns the number of assigned users per inbound_id for nodeID.
func (r *Repository) InboundUserCounts(ctx context.Context, nodeID int64) (map[int64]int, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT uc.inbound_id, COUNT(*)
		 FROM user_connections uc
		 JOIN node_inbounds ni ON ni.id = uc.inbound_id
		 WHERE ni.node_id = ?
		 GROUP BY uc.inbound_id`,
		nodeID,
	)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	out := make(map[int64]int)

	for rows.Next() {
		var (
			inboundID int64
			count     int
		)

		if err := rows.Scan(&inboundID, &count); err != nil {
			return nil, err
		}

		out[inboundID] = count
	}

	return out, rows.Err()
}
