package duplicati

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/pkg/connector"
	"resty.dev/v3"
)

type backup struct {
	ID        string
	Name      string
	Finished  time.Time
	ErrorDate time.Time
	Failed    bool
	Raw       json.RawMessage
}

type loginResponse struct {
	AccessToken string `json:"AccessToken"`
}

type backupRow struct {
	Backup *backupBody `json:"Backup"`
}

type backupBody struct {
	ID       any               `json:"ID"`
	Name     string            `json:"Name"`
	Metadata map[string]string `json:"Metadata"`
}

type client struct {
	rc       *resty.Client
	password string
	mu       sync.Mutex
	token    string
}

func newClient(endpoint, password string) *client {
	return &client{rc: connector.NewHTTPClient(endpoint), password: password}
}

func (c *client) listBackups(ctx context.Context) ([]backup, error) {
	if err := c.ensureLogin(ctx); err != nil {
		return nil, err
	}
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+c.token).
		Get("/api/v1/backups")
	if err != nil {
		return nil, fmt.Errorf("duplicati backups: %w", err)
	}
	if resp != nil && resp.StatusCode() == 401 {
		c.mu.Lock()
		c.token = ""
		c.mu.Unlock()
		if err := c.ensureLogin(ctx); err != nil {
			return nil, err
		}
		resp, err = c.rc.R().
			SetContext(ctx).
			SetHeader("Authorization", "Bearer "+c.token).
			Get("/api/v1/backups")
		if err != nil {
			return nil, fmt.Errorf("duplicati backups: %w", err)
		}
	}
	if err := connector.CheckResponse(resp); err != nil {
		return nil, err
	}
	var rows []json.RawMessage
	if err := sonic.Unmarshal(resp.Bytes(), &rows); err != nil {
		return nil, fmt.Errorf("duplicati backups decode: %w", err)
	}
	var out []backup
	for _, raw := range rows {
		var row backupRow
		if err := sonic.Unmarshal(raw, &row); err != nil {
			return nil, fmt.Errorf("duplicati backup decode: %w", err)
		}
		if row.Backup == nil {
			continue
		}
		id := anyString(row.Backup.ID)
		if id == "" {
			continue
		}
		meta := row.Backup.Metadata
		if meta == nil {
			meta = map[string]string{}
		}
		finished := connector.ParseTime(meta["LastBackupFinished"])
		errorDate := connector.ParseTime(meta["LastErrorDate"])
		out = append(out, backup{
			ID:        id,
			Name:      row.Backup.Name,
			Finished:  finished,
			ErrorDate: errorDate,
			Failed:    isFailedRun(finished, errorDate),
			Raw:       raw,
		})
	}
	return out, nil
}

func (c *client) ensureLogin(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" {
		return nil
	}
	resp, err := c.rc.R().
		SetContext(ctx).
		SetHeader("Content-Type", "application/json").
		SetBody(map[string]string{"Password": c.password}).
		Post("/api/v1/auth/login")
	if err != nil {
		return fmt.Errorf("duplicati login: %w", err)
	}
	if err := connector.CheckResponse(resp); err != nil {
		return err
	}
	var decoded loginResponse
	if err := sonic.Unmarshal(resp.Bytes(), &decoded); err != nil {
		return fmt.Errorf("duplicati login decode: %w", err)
	}
	if decoded.AccessToken == "" {
		return errors.New("duplicati login: empty AccessToken")
	}
	c.token = decoded.AccessToken
	return nil
}

func isFailedRun(finished, errorDate time.Time) bool {
	if errorDate.IsZero() {
		return false
	}
	if finished.IsZero() {
		return true
	}
	return !errorDate.Before(finished)
}

func anyString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%.0f", t)
	default:
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
}
