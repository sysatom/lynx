package server

import (
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector"
	"github.com/sysatom/lynx/pkg/connector/memos"
	"github.com/sysatom/lynx/pkg/connector/miniflux"
	"github.com/sysatom/lynx/pkg/connector/transmission"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
)

// buildConnectors constructs every enabled polling connector and the
// catalog entries they contribute, on top of the built-in entries.
// GitHub is not built here: it stays on its webhook path.
func buildConnectors(cfg config.Config) ([]connector.Connector, []event.TypeCatalogEntry, error) {
	var connectors []connector.Connector
	if cfg.Connectors.Miniflux.Enabled {
		c, err := miniflux.New(cfg.Connectors.Miniflux)
		if err != nil {
			return nil, nil, err
		}
		connectors = append(connectors, c)
	}
	if cfg.Connectors.Transmission.Enabled {
		c, err := transmission.New(cfg.Connectors.Transmission)
		if err != nil {
			return nil, nil, err
		}
		connectors = append(connectors, c)
	}
	if cfg.Connectors.Memos.Enabled {
		c, err := memos.New(cfg.Connectors.Memos)
		if err != nil {
			return nil, nil, err
		}
		connectors = append(connectors, c)
	}
	entries := event.DefaultCatalogEntries()
	names := make([]string, 0, len(connectors))
	for _, c := range connectors {
		entries = append(entries, c.CatalogEntries()...)
		names = append(names, c.Name())
	}
	if len(names) > 0 {
		flog.Module("server").Info().Strs("connectors", names).Msg("polling connectors enabled")
	}
	return connectors, entries, nil
}
