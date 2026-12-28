package library

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Discover capabilities before routing so ordinary language can select a useful app.
func (w *Kiwix) mcpMenu(ctx context.Context, m *MCPManager, session string, all []MCPServer) ([]MCPServer, string) {
	servers := []MCPServer{}
	var menu strings.Builder
	menu.WriteString("Available local applications and capabilities:\n")
	for _, s := range all {
		if !s.Enabled {
			continue
		}
		servers = append(servers, s)
		fmt.Fprintf(&menu, "%d. %s\n", len(servers), s.Name)
		probe, cancel := context.WithTimeout(ctx, 4*time.Second)
		result, e := m.Handle(probe, w.l, session, MCPRequest{Action: "tools", ID: s.ID})
		cancel()
		if e != nil {
			menu.WriteString("Connection unavailable.\n")
			continue
		}
		tools := result.(map[string]any)["Tools"].([]MCPTool)
		for i, t := range tools {
			if i >= 18 {
				break
			}
			fmt.Fprintf(&menu, "%s: %s\n", t.Name, cadClip(t.Description, 160))
		}
	}
	return servers, menu.String()
}
