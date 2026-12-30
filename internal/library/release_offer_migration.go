package library

import (
	"context"
	"sort"
)

const releaseOfferSchema = 2

// Old launchers cached advisory tags without download assets. A recent daily
// check must not suppress the one-time conversion to verified download choices.
// Target only cached, actionable standalone repositories, never the full feed.
func legacyReleaseOfferRepos(notices []ReleaseNotice) map[string]bool {
	baselines, e := releaseBaselines()
	out := map[string]bool{}
	if e != nil {
		return out
	}
	for _, notice := range notices {
		if notice.Failed || notice.Latest == "" || !versionAfter(notice.Latest, notice.Version) {
			continue
		}
		if radioReleaseRepo(notice.Repo) && releaseVersion(notice.Latest) != "" {
			out[notice.Repo] = true
			continue
		}
		version := offerVersion(notice.Repo, notice.Latest)
		if version == "" {
			continue
		}
		for _, base := range baselines[notice.Repo] {
			if releaseAssetName(base, notice.Repo, version) != "" {
				out[notice.Repo] = true
				break
			}
		}
	}
	return out
}

func (w *Kiwix) backfillLegacyReleaseOffers(ctx context.Context, cached []ReleaseNotice) error {
	targets := legacyReleaseOfferRepos(cached)
	var notices []ReleaseNotice
	var err error
	if len(targets) > 0 {
		scope, release, e := w.onlineContext(ctx, "GitHub")
		err = e
		if e == nil {
			notices = w.releasesForRepos(scope, targets)
			release()
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.state.Checking = false
	w.state.Background = false
	// An offline/closing/read-only transition must not mark the migration done.
	// A completed metadata attempt (even a provider failure) is marked once;
	// ordinary daily checks and the manual button remain available afterwards.
	if err != nil || ctx.Err() != nil || w.closing || !w.state.Writable || w.l.writer() != nil || !w.allowed("GitHub") || w.state.Policy.Days == 0 {
		return err
	}
	merged := []ReleaseNotice{}
	for _, old := range cached {
		if !targets[old.Repo] {
			merged = append(merged, old)
		}
	}
	merged = append(merged, notices...)
	sort.Slice(merged, func(i, j int) bool { return merged[i].Repo < merged[j].Repo })
	w.state.Log.Releases = merged
	w.state.Log.ReleaseOfferSchema = releaseOfferSchema
	// Preserve Attempt/Success/Failure, history, usage and the daily schedule.
	// This backfill never fetches Kiwix or queues software automatically.
	w.saveLog()
	return nil
}
