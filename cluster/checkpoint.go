package cluster

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Eilen6316/workstave/internal/redact"
)

const maxSnapshot = 4 << 20

// Checkpoint is an explicit, small logical snapshot. Revision must identify
// the inputs, including base workspace revision, and recovery format.
// Only include approved non-secret files. Native process memory is not saved.
type Checkpoint struct {
	Sequence int64
	Revision string
	Progress string
	Files    map[string][]byte
}

func snapshotPath(path string) bool {
	if !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, "\\:") || !filepath.IsLocal(path) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

// Capture reads an explicit list of regular files from a quiescent workspace.
// OpenRoot confines path resolution even if a parent component is a symlink.
func (c *Checkpoint) Capture(dir string, paths ...string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	files := make(map[string][]byte)
	left := int64(maxSnapshot)
	for _, path := range paths {
		if !snapshotPath(path) {
			return fmt.Errorf("cluster: unsupported snapshot path %q", path)
		}
		info, err := root.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("cluster: regular files only")
		}
		f, err := root.Open(path)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(f, left+1))
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		left -= int64(len(data))
		if left < 0 {
			return errors.New("cluster: workspace exceeds 4 MiB")
		}
		files[path] = data
	}
	c.Files = files
	return nil
}

// Restore writes to a fresh private directory. The caller owns cleanup.
func (c Checkpoint) Restore(parent string) (string, error) {
	dir, err := os.MkdirTemp(parent, "workstave-")
	if err != nil {
		return "", err
	}
	for path, data := range c.Files {
		if !snapshotPath(path) {
			return "", errors.Join(errors.New("cluster: invalid checkpoint path"), os.RemoveAll(dir))
		}
		name := filepath.Join(dir, filepath.FromSlash(path))
		if err = os.MkdirAll(filepath.Dir(name), 0700); err == nil {
			err = os.WriteFile(name, data, 0600)
		}
		if err != nil {
			return "", errors.Join(err, os.RemoveAll(dir))
		}
	}
	return dir, nil
}

func (q *Queue) Save(ctx context.Context, l Lease, c Checkpoint) error {
	if c.Sequence <= 0 || c.Revision == "" {
		return errors.New("cluster: invalid checkpoint identity")
	}
	c.Progress = redact.String(c.Progress)
	payload, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if len(payload) > 6<<20 {
		return errors.New("cluster: encoded checkpoint exceeds 6 MiB")
	}
	return q.owned(ctx, l, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO workstave_checkpoints(tenant,run_id,sequence,revision,progress)
 SELECT $1,$2,$3::bigint,$4,$5 WHERE NOT EXISTS (
 SELECT 1 FROM workstave_checkpoints WHERE tenant=$1 AND run_id=$2 AND sequence>=$3)`,
			q.tenant, l.Token.RunID, c.Sequence, c.Revision, payload)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return errors.New("cluster: checkpoint sequence did not advance")
		}
		return nil
	})
}

// Load selects a checkpoint only from the named run of this same Work and
// Task. The current attempt must already have been independently authorized.
func (q *Queue) Load(ctx context.Context, l Lease, sourceRun, revision string) (Checkpoint, error) {
	var c Checkpoint
	err := q.owned(ctx, l, func(tx *sql.Tx) error {
		var payload []byte
		err := tx.QueryRowContext(ctx, `SELECT c.progress FROM workstave_checkpoints c JOIN workstave_jobs j USING(tenant,run_id)
 WHERE c.tenant=$1 AND c.run_id=$2 AND j.work_id=$3 AND j.task_id=$4 AND c.revision=$5
 ORDER BY c.sequence DESC LIMIT 1`, q.tenant, sourceRun, l.Token.WorkID, l.Token.TaskID, revision).Scan(&payload)
		if err != nil {
			return err
		}
		return json.Unmarshal(payload, &c)
	})
	if err != nil {
		return Checkpoint{}, err
	}
	return c, nil
}
