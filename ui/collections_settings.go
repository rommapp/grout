package ui

import (
	"context"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

func collectionsTurnedOn(before, after config.Config) bool {
	turnedOn := func(was, now bool) bool { return !was && now }
	return turnedOn(before.ShowRegularCollections, after.ShowRegularCollections) ||
		turnedOn(before.ShowSmartCollections, after.ShowSmartCollections) ||
		turnedOn(before.ShowVirtualCollections, after.ShowVirtualCollections)
}

func collectionViewOptions() []gaba.Option {
	return []gaba.Option{
		{DisplayName: localize("collection_view_platform", "Platform"), Value: config.CollectionViewPlatform},
		{DisplayName: localize("collection_view_unified", "Unified"), Value: config.CollectionViewUnified},
	}
}

func collectionsRows() []settingRow {
	return []settingRow{
		{
			key: settingKeyCollections, label: localize("settings_show_collections", "Collections"),
			options: showHide(),
			get:     func(c config.Config) any { return c.ShowRegularCollections },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.ShowRegularCollections = &b },
		},
		{
			key: settingKeySmartCollections, label: localize("settings_show_smart_collections", "Smart Collections"),
			options: showHide(),
			get:     func(c config.Config) any { return c.ShowSmartCollections },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.ShowSmartCollections = &b },
		},
		{
			key: settingKeyVirtualCollections, label: localize("settings_show_virtual_collections", "Virtual Collections"),
			options: showHide(),
			get:     func(c config.Config) any { return c.ShowVirtualCollections },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.ShowVirtualCollections = &b },
		},
		{
			key: settingKeyCollectionView, label: localize("settings_collection_view", "Collection View"),
			options: collectionViewOptions(),
			get:     func(c config.Config) any { return c.CollectionView },
			set:     func(p *grout.SettingsPatch, v any) { k := v.(config.CollectionView); p.CollectionView = &k },
			def:     config.CollectionViewPlatform,
		},
	}
}

func (s *screens) collectionsSettings(any) (any, error) {
	table := settingsTable{
		title:  localize("settings_collections", "Collections Settings"),
		footer: settingsFooter(),
		rows:   collectionsRows(),
	}
	res, err := s.runTable(table, nil, tableCursor{})
	if err != nil {
		return nil, err
	}
	if res.action == tableSaved && collectionsTurnedOn(res.before, res.after) {
		if kind := s.syncCollections(); kind != "" {
			return Outcome{Kind: kind}, nil
		}
	}
	return Outcome{Kind: OutcomeBack}, nil
}

func (s *screens) syncCollections() OutcomeKind {
	s.pauseBackgroundRefresh()
	res := process(s.ctx, localize("collections_syncing", "Syncing collections..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
	}, func(ctx context.Context) (*grout.RefreshResult, error) {
		return s.g.Refresh(ctx, grout.RefreshOptions{}, nil)
	})
	logRefresh("collections sync", res.value, res.err)
	return s.finishCollectionsSync(res.err)
}

func (s *screens) finishCollectionsSync(err error) OutcomeKind {
	if kind := s.signedOutOn(err); kind != "" {
		return kind
	}
	if err != nil && !s.stopped() {
		showMessage(loadErrorMessage(err, s.hostURL()))
	}
	return ""
}
