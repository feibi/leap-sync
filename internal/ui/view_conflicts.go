package ui

import (
	"fmt"
	"time"

	"leap-sync/internal/model"

	"github.com/egoist/mygo/ui"
)

func (u *AppUI) viewConflicts(c *ui.Context) {
	rules, conflicts, logs, settings, _, _, _ := u.snapshot()
	presets := settings.CustomClouds
	_, targetMap := buildTargetIndex(rules)

	// Sticky sub-tab bar splitting Sync Logs & System Logs
	ui.Row(c).Padding(spaceGap, spacePage, 12, spacePage).Gap(12).AlignItems(ui.Center).Children(func() {
		pillSegmented(c, "logs-subtab", &u.logsSubTab, "同步日志", "系统日志")
		ui.Spacer(c)
		if secondaryBtn(c, "open-logs-dir", "打开日志目录", icoFolder, false).Clicked() {
			go u.openLogsDir()
		}
	})

	if u.logsSubTab == 1 {
		u.viewSystemLogsTab(c, logs)
		return
	}

	visibleLogs := filteredSyncLogsOnly(logs, rules, u.Roots, presets, u.logFilterIdx, u.logCloudFilter, "")

	// Full-width Scroll keeps scrollbar flush against the rightmost window edge.
	ui.Scroll(c.Key("conflicts-page-scroll")).Grow(1).Fill().Children(func() {
		ui.Column(c).Gap(spaceGap).Padding(0, spacePage, spacePage, spacePage).FillWidth().Children(func() {
			// Unresolved conflicts section
			surfaceCard(c).Padding(spaceCard).Gap(spaceRow).Transition(fastPanelTransition).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "未解决冲突").FontSize(typeSection).Bold().TextColor(colInk)
					if len(conflicts) > 0 {
						statusPill(c, "cf-count", fmt.Sprintf("%d 项待处理", len(conflicts)), colWarnBg, colWarnFg, colWarnDot, false)
					} else {
						statusPill(c, "cf-clean", "状态正常", colSuccessBg, colSuccessFg, colSuccessDot, false)
					}
					ui.Spacer(c)
					ui.Text(c, fmt.Sprintf("共 %d 条同步记录", len(visibleLogs))).FontSize(12).TextColor(colMuted).FontFeatures("tnum").SingleLine()
				})

				if len(conflicts) == 0 {
					ui.Row(c).Padding(8, 0).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icoCheckCircle).Size(iconSizeMd, iconSizeMd).TextColor(colSuccessDot).Shrink(0)
						ui.Text(c, "当前没有冲突副本，所有文件均保持一致").FontSize(13).TextColor(colSubtle)
					})
				} else {
					groupedList(c).Children(func() {
						for i, cf := range conflicts {
							if i > 0 {
								ui.Box(c).FillWidth().Height(1).Background(colDivider)
							}
							rec := cf
							mainTime := time.UnixMilli(rec.MainModTimeMS).Format("2006-01-02 15:04:05")
							copyTime := time.UnixMilli(rec.CopyModTimeMS).Format("2006-01-02 15:04:05")
							tgtLabel := ""
							tgtPath := ""
							if tgt, ok := targetMap[rec.TargetID]; ok {
								tgtLabel = tgt.Label
								tgtPath = tgt.TargetPath
							}

							// Flat conflict item separated by hairlines (zero nested card-in-card borders)
							ui.Column(c.Key("cf-" + rec.ID)).Padding(12, 0).Gap(10).Children(func() {
								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, icoAlert).Size(iconSizeMd, iconSizeMd).TextColor(colWarnDot).Shrink(0)
									ui.Text(c, rec.RelPath).Grow(1).MinWidth(0).FontSize(14).Bold().TextColor(colInk).SingleLine().Ellipsis("…")
									if tgtLabel != "" {
										ui.Row(c).Padding(3, 8).Gap(5).Radius(radiusBtn).Background(colInsetBg).AlignItems(ui.Center).Children(func() {
											renderTargetIcon(c, tgtLabel, tgtPath, u.Roots, presets, iconSizeCloud)
											ui.Text(c, tgtLabel).FontSize(12).FontWeight(500).TextColor(colMuted).SingleLine()
										})
									}
								})

								ui.Row(c).Gap(10).FillWidth().AlignItems(ui.Stretch).Children(func() {
									ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(12).Gap(4).Radius(radiusBtn).Background(colInsetBg).Children(func() {
										ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
											ui.Box(c).Size(6, 6).Radius(radiusPill).Background(colSuccessDot)
											ui.Text(c, "当前主文件").FontSize(12).FontWeight(600).TextColor(colInk)
											ui.Spacer(c)
											ui.Text(c, formatBytes(rec.MainSize)).FontSize(12).FontWeight(500).TextColor(colMuted).FontFeatures("tnum")
										})
										ui.Text(c, mainTime).FontSize(11).TextColor(colSubtle).FontFeatures("tnum")
										ui.Text(c, rec.MainPath).FontSize(11).TextColor(colUnit).SingleLine().Ellipsis("…")
									})

									ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(12).Gap(4).Radius(radiusBtn).Background(colWarnSoftBg).Children(func() {
										ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
											ui.Box(c).Size(6, 6).Radius(radiusPill).Background(colWarnDot)
											ui.Text(c, "冲突副本").FontSize(12).FontWeight(600).TextColor(colWarnFg)
											ui.Spacer(c)
											ui.Text(c, formatBytes(rec.CopySize)).FontSize(12).FontWeight(500).TextColor(colWarnFg).FontFeatures("tnum")
										})
										ui.Text(c, copyTime).FontSize(11).TextColor(colWarnSubFg).FontFeatures("tnum")
										ui.Text(c, rec.ConflictPath).FontSize(11).TextColor(colWarnSubFg).SingleLine().Ellipsis("…")
									})
								})

								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Spacer(c)
									if secondaryBtn(c, "keep-main-"+rec.ID, "保留主文件并删除副本", nil, false).Clicked() {
										go func() {
											if err := u.Syncer.ResolveConflictKeepMain(rec); err != nil {
												u.setNotice("清理冲突副本失败: "+err.Error(), true)
												return
											}
											u.logSystem(model.LogInfo, "解决冲突（保留主文件）: %s", rec.RelPath)
											u.setNotice("已保留主文件并删除副本", false)
											u.Reload()
										}()
									}
									if primaryBtn(c, "use-copy-"+rec.ID, "用副本覆盖主文件", nil, false).Clicked() {
										go func() {
											if err := u.Syncer.ResolveConflictUseCopy(rec); err != nil {
												u.setNotice("恢复副本失败: "+err.Error(), true)
												return
											}
											u.Sched.SyncRule(rec.RuleID)
											u.logSystem(model.LogInfo, "解决冲突（用副本覆盖主文件）: %s", rec.RelPath)
											u.setNotice("已用副本覆盖主文件并触发同步", false)
											u.Reload()
										}()
									}
								})
							})
						}
					})
				}
			})

			// File Sync Logs card (hairline-divided grouped rows)
			surfaceCard(c).Padding(spaceCard).Gap(spaceRow).Transition(fastPanelTransition).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, "文件同步日志").FontSize(typeSection).Bold().TextColor(colInk).SingleLine()
					ui.Spacer(c)
					pillSegmented(c, "log-lvl-seg", &u.logFilterIdx, "全部", "信息", "警告", "错误")
				})

				// Cloud filter strip from unified presets (+ "更多 ▾" popover)
				filterKinds := []CloudKind{CloudAll}
				var morePresets []model.CustomCloudPreset
				if len(presets) > 0 {
					for i, p := range presets {
						if i < 3 {
							filterKinds = append(filterKinds, presetCloudKind(p.ID))
						} else {
							morePresets = append(morePresets, p)
						}
					}
					filterKinds = append(filterKinds, CloudLocal)
				} else {
					filterKinds = append(filterKinds, CloudOneDrive, CloudGDrive, CloudICloud, CloudLocal)
				}
				ui.Row(c).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, "网盘筛选").FontSize(12).FontWeight(500).TextColor(colMuted).SingleLine()
					for _, kind := range filterKinds {
						k := kind
						active := u.logCloudFilter == k
						chip := ui.ButtonBase(c.Key("log-cloud-"+string(k))).
							Height(controlSm).
							Padding(0, 10).
							Gap(5).
							Radius(radiusBtn).
							Cursor(ui.CursorPointer)
						if active {
							chip.Background(colBrandSoft).Border(1, colBrandBorder)
						} else {
							chip.Background(colInsetBg)
							if chip.Hovered() {
								chip.Background(colChipHover)
							}
						}
						chip.Children(func() {
							if k != CloudAll {
								renderCloudKindIcon(c, k, presets, 14)
							}
							txtColor := colInk
							weight := 500
							if active {
								txtColor = colBrand
								weight = 600
							}
							ui.Text(c, cloudKindLabelWithPresets(k, presets)).FontSize(12).FontWeight(weight).TextColor(txtColor).SingleLine()
						})
						if chip.Clicked() {
							u.logCloudFilter = k
						}
					}

					if len(morePresets) > 0 {
						moreActive := false
						moreLabel := "更多"
						for _, p := range morePresets {
							if u.logCloudFilter == presetCloudKind(p.ID) {
								moreActive = true
								moreLabel = p.Name
								break
							}
						}
						moreBtn := ui.ButtonBase(c.Key("log-more-clouds")).Height(controlSm).Padding(0, 10).Gap(5).Radius(radiusBtn).Cursor(ui.CursorPointer)
						if moreActive {
							moreBtn.Background(colBrandSoft).Border(1, colBrandBorder)
						} else {
							moreBtn.Background(colInsetBg)
							if moreBtn.Hovered() || u.logMoreCloudsOpen {
								moreBtn.Background(colChipHover)
							}
						}
						moreBtn.Children(func() {
							tc := colInk
							if moreActive {
								tc = colBrand
							}
							ui.Text(c, moreLabel).FontSize(12).FontWeight(500).TextColor(tc).SingleLine()
							ui.Icon(c, icoChevronDown).Size(iconSizeSm, iconSizeSm).TextColor(tc)
						})
						if moreBtn.Clicked() {
							u.logMoreCloudsOpen = !u.logMoreCloudsOpen
						}
						ui.PopoverBase(c, moreBtn, &u.logMoreCloudsOpen, func(panel ui.Element) {
							panel.MarginTop(6).MinWidth(180).Padding(6).Gap(2).Radius(radiusCtrl).Background(colCardBg).Border(1, colCardBorder).Shadow(0, 8, 24, 0, colPopShadow)
							for _, p := range morePresets {
								preset := p
								kind := presetCloudKind(preset.ID)
								item := ui.ButtonBase(c.Key("log-more-"+preset.ID)).FillWidth().Padding(7, 10).Gap(8).Radius(radiusBtn).Cursor(ui.CursorPointer)
								if u.logCloudFilter == kind {
									item.Background(colBrandSoft)
								} else if item.Hovered() {
									item.Background(colRowHover)
								}
								item.Children(func() {
									renderPresetIcon(c, preset, 16)
									ui.Text(c, preset.Name).FontSize(12).FontWeight(600).TextColor(colInk).SingleLine()
								})
								if item.Clicked() {
									u.logCloudFilter = kind
									u.logMoreCloudsOpen = false
								}
							}
						})
					}
				})

				if len(visibleLogs) == 0 {
					ui.Column(c).Padding(28).Center().Gap(6).Radius(radiusCtrl).Background(colInsetBg).Children(func() {
						ui.Text(c, "没有符合当前筛选条件的同步日志").FontSize(13).TextColor(colMuted)
					})
					return
				}

				groupedList(c).Children(func() {
					for i, entry := range visibleLogs {
						if i > 0 {
							ui.Box(c).FillWidth().Height(1).Background(colDivider)
						}
						bg, fg, lvlLabel := logLevelPillColors(entry.Level)
						kind := resolveLogCloudWithPresets(entry, targetMap, u.Roots, presets)

						row := ui.Row(c).Key(fmt.Sprintf("log-%d", entry.ID)).Padding(9, 4).Gap(10).Radius(radiusBtn).AlignItems(ui.Center)
						if row.Hovered() {
							row.Background(colRowHover)
						}
						row.Children(func() {
							ui.Text(c, entry.CreatedAt.Local().Format("2006-01-02 15:04:05")).Width(138).Shrink(0).FontSize(12).TextColor(colUnit).FontFeatures("tnum").SingleLine()
							ui.Box(c).Width(46).Shrink(0).Padding(2, 6).Radius(radiusPill).Background(bg).Center().Children(func() {
								ui.Text(c, lvlLabel).FontSize(11).FontWeight(600).TextColor(fg).SingleLine()
							})
							ui.Box(c).Width(108).Shrink(0).AlignItems(ui.Start).Children(func() {
								if kind != "" {
									lbl := cloudKindLabelWithPresets(kind, presets)
									if _, isPreset := isPresetCloudKind(kind); !isPreset {
										lbl = cloudKindShortLabel(kind)
									}
									ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
										renderCloudKindIcon(c, kind, presets, iconSizeCloud)
										ui.Text(c, lbl).FontSize(12).TextColor(colSubtle).SingleLine().Ellipsis("…")
									})
								} else {
									ui.Text(c, "通用").FontSize(12).TextColor(colUnit).SingleLine()
								}
							})
							ui.Text(c, entry.Message).Grow(1).MinWidth(0).FontSize(13).TextColor(colInk)
						})
					}
				})
			})
		})
	})
}

func (u *AppUI) viewSystemLogsTab(c *ui.Context, logs []model.SyncLogEntry) {
	sysLogs := filteredSystemLogs(logs, u.logFilterIdx, "")

	// Full-width Scroll keeps scrollbar flush against the rightmost window edge.
	ui.Scroll(c.Key("syslogs-page-scroll")).Grow(1).Fill().Children(func() {
		ui.Column(c).Gap(spaceGap).Padding(0, spacePage, spacePage, spacePage).FillWidth().Children(func() {
			surfaceCard(c).Padding(spaceCard).Gap(spaceRow).Transition(fastPanelTransition).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, "系统操作日志").FontSize(typeSection).Bold().TextColor(colInk).SingleLine()
						ui.Text(c, "记录所有规则增删改启停、预设网盘变更、设置保存与配置迁移操作").FontSize(12).TextColor(colSubtle).SingleLine()
					})
					pillSegmented(c, "syslog-lvl-seg", &u.logFilterIdx, "全部", "信息", "警告", "错误")
				})

				if len(sysLogs) == 0 {
					ui.Column(c).Padding(28).Center().Gap(6).Radius(radiusCtrl).Background(colInsetBg).Children(func() {
						ui.Text(c, "暂无系统操作记录").FontSize(13).TextColor(colMuted)
					})
					return
				}

				groupedList(c).Children(func() {
					for i, entry := range sysLogs {
						if i > 0 {
							ui.Box(c).FillWidth().Height(1).Background(colDivider)
						}
						bg, fg, lvlLabel := logLevelPillColors(entry.Level)
						cat, cleanMsg := systemLogDisplay(entry)

						row := ui.Row(c).Key(fmt.Sprintf("syslog-%d", entry.ID)).Padding(9, 4).Gap(10).Radius(radiusBtn).AlignItems(ui.Center)
						if row.Hovered() {
							row.Background(colRowHover)
						}
						row.Children(func() {
							ui.Text(c, entry.CreatedAt.Local().Format("2006-01-02 15:04:05")).Width(138).Shrink(0).FontSize(12).TextColor(colUnit).FontFeatures("tnum").SingleLine()
							ui.Box(c).Width(46).Shrink(0).Padding(2, 6).Radius(radiusPill).Background(bg).Center().Children(func() {
								ui.Text(c, lvlLabel).FontSize(11).FontWeight(600).TextColor(fg).SingleLine()
							})
							metaTag(c, cat, colBrandSoft, colMuted)
							ui.Text(c, cleanMsg).Grow(1).MinWidth(0).FontSize(13).TextColor(colInk)
						})
					}
				})
			})
		})
	})
}

func logLevelPillColors(lvl model.LogLevel) (bg, fg ui.Color, label string) {
	switch lvl {
	case model.LogWarn:
		return colWarnBg, colWarnFg, "警告"
	case model.LogError:
		return colErrBg, colErrFg, "错误"
	default:
		return colIdleBg, colMuted, "信息"
	}
}
