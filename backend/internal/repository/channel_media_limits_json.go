package repository

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type storedMediaLimits struct{ limits **service.MediaLimits }

func (m storedMediaLimits) Value() (driver.Value, error) {
	if *m.limits == nil {
		return nil, nil
	}
	b, err := json.Marshal(*m.limits)
	return string(b), err
}
func (m storedMediaLimits) Scan(v any) error {
	if v == nil {
		*m.limits = nil
		return nil
	}
	b, ok := v.([]byte)
	if !ok {
		return fmt.Errorf("invalid media_limits database type %T", v)
	}
	return json.Unmarshal(b, m.limits)
}
