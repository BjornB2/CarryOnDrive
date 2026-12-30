package library

type AIIndexQueueItem struct{ ID, Title, State, Model string }

// Match the dispatcher's stable model groups; never sort this list by title.
func (c *aiIndexControl) orderedSourceIDs(sources []aiIndexSource) []string {
	ids := []string{}
	for _, model := range []string{aiIndexModel, aiE5IndexModel} {
		for _, source := range sources {
			if c.sourceProfile(source).Model == model {
				ids = append(ids, source.ID)
			}
		}
	}
	return ids
}
func (c *aiIndexControl) queueStatus(rows []AIIndexSourceStatus) []AIIndexQueueItem {
	byID := map[string]AIIndexSourceStatus{}
	for _, row := range rows {
		byID[row.ID] = row
	}
	running := c.running && c.operation == "index"
	order := []string{}
	activeIDs := map[string]bool{}
	for _, id := range c.plan {
		activeIDs[id] = true
	}
	for _, s := range c.queue {
		activeIDs[s.ID] = true
	}
	if running {
		activeIDs[c.sourceID] = true
	}
	if running {
		order = append(order, c.sourceID)
		order = append(order, c.plan...)
		order = append(order, c.orderedSourceIDs(c.queue)...)
	}
	for _, model := range []string{aiIndexModel, aiE5IndexModel} {
		for _, id := range c.selected {
			if byID[id].Model == model {
				order = append(order, id)
			}
		}
	}
	out := []AIIndexQueueItem{}
	seen := map[string]bool{}
	for _, id := range order {
		row, ok := byID[id]
		if !ok || seen[id] || (!row.Selected && !(running && activeIDs[id])) || row.State == "complete" {
			continue
		}
		seen[id] = true
		state := "queued"
		if row.State == "error" || row.State == "failed" {
			state = "error"
		} else if row.State == "no-text" {
			state = "no-text"
		} else if running && id == c.sourceID {
			state = "active"
		} else if !running && (row.State == "paused" || row.State == "stopped" || row.Indexed > 0) {
			state = "paused"
		}
		out = append(out, AIIndexQueueItem{ID: id, Title: row.Title, State: state, Model: row.Model})
	}
	return out
}
