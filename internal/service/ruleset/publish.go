package ruleset

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/postlog/subgen/internal/entity"
)

// publish runs under the source lock. Readers keep the last good inode until rename.
func (m *Mirror) publish(ctx context.Context, sourceURL, format, path string) (err error) {
	body, err := m.download(ctx, sourceURL)
	if err != nil {
		return fmt.Errorf("%w: %w", entity.ErrMirrorUnavailable, err)
	}
	defer body.Close()

	staging := path + ".part"

	file, err := os.OpenFile(staging, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600) //nolint:gosec // local mirror digest
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			_ = os.Remove(staging)
		}
	}()

	copyErr := writeRules(file, body, format)
	if err := file.Close(); err != nil {
		return err
	}

	if copyErr != nil {
		return copyErr
	}

	return os.Rename(staging, path)
}

func writeRules(file *os.File, src io.Reader, format string) error {
	limit := maxBytesForFormat(format)

	n, err := io.Copy(file, io.LimitReader(src, limit+1))
	if err != nil {
		var diskErr *os.PathError
		if errors.As(err, &diskErr) {
			return err
		}

		return fmt.Errorf("%w: read upstream: %w", entity.ErrMirrorUnavailable, err)
	}

	if n > limit {
		return fmt.Errorf("%w: upstream file exceeds size limit", entity.ErrMirrorUnavailable)
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}

	if !matchesFormat(file, format) {
		return fmt.Errorf("%w: unexpected provider format (expected %s)", entity.ErrMirrorUnavailable, format)
	}

	return nil
}
