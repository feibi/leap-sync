package ui

import (
	"fmt"
	"strings"

	"leap-sync/internal/model"

	"github.com/egoist/mygo/ui"
)

func (u *AppUI) viewDashboard(c *ui.Context) {
	rules, conflicts, logs, settings, paused, _, _ := u.snapshot()
	autoPaused, autoReason := u.autoPauseSnapshot()
	presets := settings.CustomClouds
	winW, _ := c.Size()
	compact := winW < 1040

	enabledRules := 0
	folderRules := 0
	fileRules := 0
	totalTargets := 0
	healthyTargets := 0
	offlineOrWarn := 0
	errTargets := 0
	for _, r := range rules {
		if r.Enabled {
			enabledRules++
		}
		if r.Type == model.RuleFile {
			fileRules++
		} else {
			folderRules++
		}
		for _, tgt := range r.Targets {
			if !tgt.Enabled {
				continue
			}
			totalTargets++
			switch tgt.Status {
			case model.StatusIdle, model.StatusSyncing:
				healthyTargets++
			case model.StatusError:
				errTargets++
			default:
				offlineOrWarn++
			}
		}
	}

	healthSummary := buildHealthSummary(enabledRules, totalTargets, offlineOrWarn, errTargets, len(conflicts), paused, autoPaused, autoReason)

	// Full-width Scroll keeps scrollbar flush against the rightmost window edge.
	ui.Scroll(c.Key("dash-scroll")).Grow(1).Fill().Children(func() {
		ui.Column(c).Gap(spaceGap).Padding(spaceGap, spacePage, spacePage, spacePage).FillWidth().Children(func() {
			// Compact 1-line live health summary
			ui.Row(c).Padding(0, 2).Gap(8).AlignItems(ui.Center).Children(func() {
				dot := colSuccessDot
				if autoPaused {
					dot = colCyan
				}
				if paused || offlineOrWarn > 0 || len(conflicts) > 0 {
					dot = colWarnDot
				}
				if errTargets > 0 {
					dot = colErrDot
				}
				ui.Box(c).Size(7, 7).Radius(radiusPill).Background(dot).Shrink(0)
				ui.Text(c, healthSummary).FontSize(12).TextColor(colSubtle).SingleLine()
			})

			// Row 1: Guardian control card side-by-side with 2x2 KPI grid
			if compact {
				ui.Column(c).Key("dash-row1-col").Gap(spaceGap).FillWidth().Transition(fastPanelTransition).Children(func() {
					u.renderGuardianHeroCard(c, rules, presets, healthyTargets, totalTargets, paused, autoPaused, autoReason)
					u.renderDashKPIGrid(c, presets, healthyTargets, totalTargets, offlineOrWarn, errTargets, enabledRules, folderRules, fileRules, len(conflicts))
				})
			} else {
				ui.Row(c).Key("dash-row1-row").Gap(spaceGap).FillWidth().AlignItems(ui.Stretch).Transition(fastPanelTransition).Children(func() {
					ui.Box(c).Key("dash-hero-wrap").Grow(1.25).Basis(0).MinWidth(0).Transition(fastPanelTransition).Children(func() {
						u.renderGuardianHeroCard(c, rules, presets, healthyTargets, totalTargets, paused, autoPaused, autoReason)
					})
					ui.Box(c).Key("dash-kpi-wrap").Grow(1).Basis(0).MinWidth(0).Transition(fastPanelTransition).Children(func() {
						u.renderDashKPIGrid(c, presets, healthyTargets, totalTargets, offlineOrWarn, errTargets, enabledRules, folderRules, fileRules, len(conflicts))
					})
				})
			}

			// Row 2: Sync activity line chart side-by-side with recent sync stream
			if compact {
				ui.Column(c).Key("dash-row2-col").Gap(spaceGap).FillWidth().Transition(fastPanelTransition).Children(func() {
					u.renderActivityCard(c, rules, logs)
					u.renderRecentLogsCard(c, rules, logs)
				})
			} else {
				ui.Row(c).Key("dash-row2-row").Gap(spaceGap).FillWidth().AlignItems(ui.Stretch).Transition(fastPanelTransition).Children(func() {
					ui.Box(c).Key("dash-act-wrap").Grow(1.2).Basis(0).MinWidth(0).Transition(fastPanelTransition).Children(func() {
						u.renderActivityCard(c, rules, logs)
					})
					ui.Box(c).Key("dash-logs-wrap").Grow(1).Basis(0).MinWidth(0).Transition(fastPanelTransition).Children(func() {
						u.renderRecentLogsCard(c, rules, logs)
					})
				})
			}

			// Row 3: Rules overview table
			u.renderDashRulesCard(c, rules, len(rules))
		})
	})
}

func buildHealthSummary(enabledRules, totalTargets, offlineOrWarn, errTargets, conflicts int, paused, autoPaused bool, autoReason string) string {
	if enabledRules == 0 && totalTargets == 0 {
		return "尚未启用任何同步规则，前往「同步规则」创建第一条规则"
	}
	parts := []string{fmt.Sprintf("%d 条规则启用", enabledRules)}
	switch {
	case paused:
		parts = append(parts, "自动调度已手动暂停")
	case autoPaused:
		if autoReason != "" {
			parts = append(parts, autoReason+"，已自动暂停")
		} else {
			parts = append(parts, "休眠/空闲，已自动暂停")
		}
	case totalTargets > 0 && offlineOrWarn == 0 && errTargets == 0:
		parts = append(parts, fmt.Sprintf("%d 个目标全部健康", totalTargets))
	default:
		if offlineOrWarn > 0 {
			parts = append(parts, fmt.Sprintf("%d 个目标离线或熔断已隔离", offlineOrWarn))
		}
		if errTargets > 0 {
			parts = append(parts, fmt.Sprintf("%d 个目标同步错误", errTargets))
		}
	}
	if conflicts > 0 {
		parts = append(parts, fmt.Sprintf("%d 项冲突待处理", conflicts))
	}
	return strings.Join(parts, "，")
}

// renderDashKPIGrid arranges all 4 KPIs in a compact 2x2 grid alongside the Hero card.
func (u *AppUI) renderDashKPIGrid(c *ui.Context, presets []model.CustomCloudPreset, healthyTargets, totalTargets, offlineOrWarn, errTargets, enabledRules, folderRules, fileRules, conflictCount int) {
	detected := detectedCloudCount(u.Roots)
	totalDrives := len(presets)
	if totalDrives == 0 {
		totalDrives = 3
	} else {
		stats := buildCloudHealthStatsWithPresets(nil, u.Roots, presets)
		ready := 0
		for _, s := range stats {
			if s.detected {
				ready++
			}
		}
		detected = ready
	}

	kpiTile := func(key, label string, ico *ui.SVG, icoColor ui.Color, mainVal, unitVal string, mainColor ui.Color, sub string, subColor ui.Color, warnBorder bool, onClick func()) {
		card := surfaceCard(c).Key(key).Grow(1).Basis(0).MinWidth(0).Padding(14, 16).Gap(6)
		if warnBorder {
			card.Border(1, colWarnBorder)
		}
		if onClick != nil {
			card.Cursor(ui.CursorPointer)
			if card.Hovered() {
				card.Background(colRowHover)
			}
		}
		card.Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, ico).Size(iconSizeMd, iconSizeMd).TextColor(icoColor).Shrink(0)
				ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(colSubtle).SingleLine()
			})
			twoToneMetric(c, mainVal, unitVal, 24, 13, mainColor, colUnit)
			ui.Text(c, sub).FontSize(11).TextColor(subColor).SingleLine().Ellipsis("…")
		})
		if onClick != nil && card.Clicked() {
			onClick()
		}
	}

	targetSub := "暂无启用目标"
	targetSubColor := colSubtle
	if totalTargets > 0 {
		if errTargets > 0 {
			targetSub = fmt.Sprintf("错误 %d · 隔离 %d", errTargets, offlineOrWarn)
			targetSubColor = colErrFg
		} else if offlineOrWarn > 0 {
			targetSub = fmt.Sprintf("离线/熔断隔离 %d", offlineOrWarn)
			targetSubColor = colWarnFg
		} else {
			targetSub = "全部状态正常"
			targetSubColor = colSuccessFg
		}
	}

	cfIcoColor := colSubtle
	cfMainColor := colInk
	cfSub := "暂无冲突副本"
	cfSubColor := colSubtle
	if conflictCount > 0 {
		cfIcoColor = colWarnFg
		cfMainColor = colWarnFg
		cfSub = "点击对比并处理"
		cfSubColor = colWarnFg
	}

	ui.Column(c).Fill().Gap(spaceRow).Children(func() {
		ui.Row(c).Grow(1).Basis(0).Gap(spaceRow).FillWidth().AlignItems(ui.Stretch).Children(func() {
			kpiTile("kpi-targets", "健康目标", icoShieldCheck, colSuccessDot,
				fmt.Sprintf("%d", healthyTargets), fmt.Sprintf(" /%d", totalTargets), colInk,
				targetSub, targetSubColor, false, nil)
			kpiTile("kpi-rules", "已启用规则", icoRules, colMuted,
				fmt.Sprintf("%d", enabledRules), " 条", colInk,
				fmt.Sprintf("目录 %d · 单文件 %d", folderRules, fileRules), colSubtle, false,
				func() { u.switchTab("rules") })
		})
		ui.Row(c).Grow(1).Basis(0).Gap(spaceRow).FillWidth().AlignItems(ui.Stretch).Children(func() {
			kpiTile("kpi-conflicts", "待处理冲突", icoAlert, cfIcoColor,
				fmt.Sprintf("%d", conflictCount), " 项", cfMainColor,
				cfSub, cfSubColor, conflictCount > 0,
				func() {
					u.logsSubTab = 0
					u.switchTab("conflicts")
				})
			kpiTile("kpi-clouds", "预设网盘", icoCloud, colMuted,
				fmt.Sprintf("%d", detected), fmt.Sprintf(" /%d", totalDrives), colInk,
				"点击管理网盘预设", colSubtle, false,
				func() { u.switchTab("settings") })
		})
	})
}

// renderGuardianHeroCard keeps a single clean surface with NO nested white card boxes inside.
func (u *AppUI) renderGuardianHeroCard(c *ui.Context, rules []model.SyncRule, presets []model.CustomCloudPreset, healthyTargets, totalTargets int, paused, autoPaused bool, autoReason string) {
	lastSync := latestSyncTime(rules)

	ui.Column(c).
		Fill().
		Padding(spaceCard).
		Gap(14).
		Radius(radiusCard).
		Background(colHeroBg).
		Border(1, colHeroBorder).
		Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(2).Grow(1).Children(func() {
					ui.Text(c, "守护引擎").FontSize(typeSection).Bold().TextColor(colInk).SingleLine()
					ui.Text(c, "实时监听与定时兜底调度").FontSize(12).TextColor(colSubtle).SingleLine()
				})
				switch {
				case paused:
					statusPill(c, "hero-paused", "已暂停", colWarnBg, colWarnFg, colWarnDot, false)
				case autoPaused:
					lbl := "自动暂停"
					if autoReason != "" {
						lbl = autoReason
					}
					statusPill(c, "hero-autopaused", lbl, colCyanSoft, colCyanFg, colCyan, false)
				default:
					statusPill(c, "hero-running", "运行中", colSuccessBg, colSuccessFg, colSuccessDot, true)
				}
			})

			mainVal := "待机"
			unitVal := "  等待首次同步"
			if paused {
				mainVal = "已暂停"
				unitVal = "  自动轮询挂起"
			} else if autoPaused {
				mainVal = "已暂停"
				if autoReason != "" {
					unitVal = "  " + autoReason
				} else {
					unitVal = "  休眠/空闲"
				}
			} else if lastSync != nil {
				mainVal = lastSync.Local().Format("15:04:05")
				unitVal = fmt.Sprintf("  在线 %d/%d", healthyTargets, totalTargets)
			} else if totalTargets > 0 {
				mainVal = fmt.Sprintf("%d", healthyTargets)
				unitVal = fmt.Sprintf(" /%d 目标就绪", totalTargets)
			}
			twoToneMetric(c, mainVal, unitVal, 30, 13, colInk, colSubtle)

			// Flat hairline-divided cloud status strip (no nested boxes)
			stats := buildCloudHealthStatsWithPresets(rules, u.Roots, presets)
			limit := len(stats)
			if limit > 4 {
				limit = 4
			}
			if limit > 0 {
				ui.Box(c).FillWidth().Height(1).Background(colSidebarSep)
				ui.Row(c).Gap(12).FillWidth().AlignItems(ui.Center).Children(func() {
					for i, st := range stats[:limit] {
						if i > 0 {
							ui.Box(c).Width(1).Height(26).Background(colSidebarSep).Shrink(0)
						}
						dot := colIdleDot
						statusText := "未探测"
						if st.detected {
							switch {
							case st.errCount > 0:
								dot = colErrDot
								statusText = "错误"
							case st.warn > 0:
								dot = colWarnDot
								statusText = "隔离"
							case st.total > 0:
								dot = colSuccessDot
								statusText = fmt.Sprintf("%d/%d", st.healthy, st.total)
							default:
								dot = colSuccessDot
								statusText = "已挂载"
							}
						}
						tileLabel := st.label
						if st.preset == nil {
							tileLabel = cloudKindShortLabel(st.kind)
						}
						ui.Column(c).
							Key("hero-cloud-"+string(st.kind)).
							Grow(1).
							Basis(0).
							MinWidth(0).
							Gap(3).
							Children(func() {
								ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
									if st.preset != nil {
										renderPresetIcon(c, *st.preset, iconSizeCloud)
									} else {
										renderCloudIcon(c, st.kind, iconSizeCloud)
									}
									ui.Text(c, tileLabel).Grow(1).MinWidth(0).FontSize(12).FontWeight(500).TextColor(colInk).SingleLine().Ellipsis("…")
								})
								ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
									ui.Box(c).Size(5, 5).Radius(radiusPill).Background(dot).Shrink(0)
									ui.Text(c, statusText).FontSize(11).TextColor(colSubtle).FontFeatures("tnum").SingleLine()
								})
							})
					}
				})
			}

			ui.Spacer(c)

			ui.Row(c).Gap(10).FillWidth().Children(func() {
				pauseLabel := "暂停同步"
				pauseIcon := icoPause
				if paused {
					pauseLabel = "恢复同步"
					pauseIcon = icoPlay
				}
				pBtn := secondaryBtn(c, "hero-pause", pauseLabel, pauseIcon, false).Grow(1)
				if pBtn.Clicked() {
					next := !paused
					go func() {
						if err := u.Sched.SetPaused(next); err != nil {
							u.setNotice("切换暂停状态失败: "+err.Error(), true)
							return
						}
						if next {
							u.logSystem(model.LogWarn, "暂停自动同步调度")
						} else {
							u.logSystem(model.LogInfo, "恢复自动同步调度")
						}
						u.Reload()
					}()
				}

				syncBtn := primaryBtn(c, "hero-sync-all", "立即全部同步", icoRefresh, len(rules) == 0).Grow(1.2)
				if syncBtn.Clicked() {
					u.Sched.SyncAll()
					u.logSystem(model.LogInfo, "手动触发全部启用规则同步")
					u.setNotice("已触发全部启用规则同步", false)
				}
			})
		})
}

func (u *AppUI) renderActivityCard(c *ui.Context, rules []model.SyncRule, logs []model.SyncLogEntry) {
	bars, totalLogs, isEmpty := buildActivityBars(rules, logs, u.activityTypeIdx)
	maxCount := 0
	for _, b := range bars {
		if b.count > maxCount {
			maxCount = b.count
		}
	}

	surfaceCard(c).Fill().Padding(spaceCard).Gap(14).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "同步活动").FontSize(typeSection).Bold().TextColor(colInk).SingleLine()
				sub := fmt.Sprintf("最近 %d 条记录按规则分布", totalLogs)
				if isEmpty {
					sub = "暂无匹配的同步记录"
				}
				ui.Text(c, sub).FontSize(12).TextColor(colSubtle).SingleLine()
			})
			pillSegmented(c, "dash-act-seg", &u.activityTypeIdx, "全部", "目录", "单文件")
		})

		ui.Spacer(c)

		// Line chart with compact Y-axis ticks on left
		ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(24).Shrink(0).Padding(2, 0, 2, 0).Justify(ui.SpaceBetween).AlignItems(ui.End).Children(func() {
				maxLbl := "—"
				if maxCount > 0 {
					maxLbl = fmt.Sprintf("%d", maxCount)
				}
				ui.Text(c, maxLbl).FontSize(11).TextColor(colUnit).FontFeatures("tnum").SingleLine()
				ui.Text(c, "0").FontSize(11).TextColor(colUnit).FontFeatures("tnum").SingleLine()
			})
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				activityLineChart(c, "dash-act-line", bars, isEmpty, 138)
			})
		})

		// X-axis labels aligned beneath the line chart
		ui.Row(c).Padding(0, 0, 0, 32).Gap(4).FillWidth().Children(func() {
			for i, b := range bars {
				lblColor := colSubtle
				if b.active && !isEmpty {
					lblColor = colInk
				}
				ui.Text(c, b.label).Key(fmt.Sprintf("act-lbl-%d", i)).Grow(1).Basis(0).MinWidth(0).FontSize(11).TextColor(lblColor).TextAlign(ui.Center).SingleLine().Ellipsis("…")
			}
		})
	})
}

func (u *AppUI) renderRecentLogsCard(c *ui.Context, rules []model.SyncRule, logs []model.SyncLogEntry) {
	_, _, _, settings, _, _, _ := u.snapshot()
	presets := settings.CustomClouds
	_, targetMap := buildTargetIndex(rules)
	syncOnly := filteredSyncLogsOnly(logs, rules, u.Roots, presets, 0, CloudAll, "")

	surfaceCard(c).Fill().Padding(spaceCard).Gap(spaceRow).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "同步动态").FontSize(typeSection).Bold().TextColor(colInk).SingleLine()
				ui.Text(c, "最近执行的文件同步事件").FontSize(12).TextColor(colSubtle).SingleLine()
			})
			if textLinkBtn(c, "dash-view-logs", "查看全部 →").Clicked() {
				u.logsSubTab = 0
				u.switchTab("conflicts")
			}
		})

		if len(syncOnly) == 0 {
			ui.Column(c).Grow(1).Padding(24).Center().Children(func() {
				ui.Text(c, "暂无同步动态记录").FontSize(13).TextColor(colSubtle)
			})
			return
		}

		limit := len(syncOnly)
		if limit > 5 {
			limit = 5
		}
		groupedList(c).Children(func() {
			for i, entry := range syncOnly[:limit] {
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(colDivider)
				}
				fg := colSuccessFg
				ico := icoArrowUpRight
				if entry.Level == model.LogWarn {
					fg = colWarnFg
					ico = icoAlert
				} else if entry.Level == model.LogError {
					fg = colErrFg
					ico = icoClose
				}
				kind := resolveLogCloudWithPresets(entry, targetMap, u.Roots, presets)

				row := ui.Row(c).Key(fmt.Sprintf("recent-log-%d", entry.ID)).Padding(9, 4).Gap(9).Radius(radiusBtn).AlignItems(ui.Center)
				if row.Hovered() {
					row.Background(colRowHover)
				}
				row.Children(func() {
					ui.Icon(c, ico).Size(iconSizeSm, iconSizeSm).TextColor(fg).Shrink(0)
					ui.Text(c, entry.Message).Grow(1).MinWidth(0).FontSize(12).TextColor(colInk).SingleLine().Ellipsis("…")
					if kind != "" {
						renderCloudKindIcon(c, kind, presets, iconSizeCloud)
					}
					ui.Text(c, entry.CreatedAt.Local().Format("15:04:05")).FontSize(11).TextColor(colUnit).FontFeatures("tnum").Shrink(0).SingleLine()
				})
			}
		})
	})
}

func (u *AppUI) renderDashRulesCard(c *ui.Context, visibleRules []model.SyncRule, totalRuleCount int) {
	surfaceCard(c).FillWidth().Padding(spaceCard).Gap(spaceRow).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "同步规则与目标").FontSize(typeSection).Bold().TextColor(colInk).SingleLine()
				ui.Text(c, fmt.Sprintf("共 %d 条已配置规则", totalRuleCount)).FontSize(12).TextColor(colSubtle).FontFeatures("tnum").SingleLine()
			})
			if textLinkBtn(c, "dash-manage-rules", "管理全部 →").Clicked() {
				u.switchTab("rules")
			}
		})

		if totalRuleCount == 0 {
			ui.Column(c).Padding(24, 16).Gap(10).Center().Children(func() {
				iconBadge(c, icoRules, colBrandSoft, colBrand, badgeMd)
				ui.Text(c, "还没有配置同步规则").FontSize(14).FontWeight(600).TextColor(colInk)
				ui.Text(c, "创建 1 对 N 目录或单文件规则，即可自动双向同步").FontSize(12).TextColor(colSubtle)
				if primaryBtn(c, "dash-empty-add", "添加第一条规则", icoPlus, false).Clicked() {
					u.switchTab("rules")
					u.openNewRuleForm(model.RuleFolder)
				}
			})
			return
		}

		groupedList(c).Children(func() {
			// Table header
			ui.Row(c).Padding(8, 8).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "规则名").Grow(1).MinWidth(140).FontSize(11).FontWeight(500).TextColor(colSubtle).SingleLine()
				ui.Text(c, "类型").Width(54).FontSize(11).FontWeight(500).TextColor(colSubtle).SingleLine()
				ui.Text(c, "目标").Width(44).FontSize(11).FontWeight(500).TextColor(colSubtle).SingleLine()
				ui.Text(c, "上次同步").Width(58).FontSize(11).FontWeight(500).TextColor(colSubtle).SingleLine()
				ui.Text(c, "状态").Width(88).FontSize(11).FontWeight(500).TextColor(colSubtle).SingleLine()
				ui.Text(c, "操作").Width(58).FontSize(11).FontWeight(500).TextColor(colSubtle).TextAlign(ui.End).SingleLine()
			})

			for _, r := range visibleRules {
				ui.Box(c).FillWidth().Height(1).Background(colDivider)
				rule := r
				st := computeRuleStats(rule)
				row := ui.Row(c).Key("dash-row-"+rule.ID).Padding(9, 8).Gap(10).Radius(radiusBtn).AlignItems(ui.Center)
				if row.Hovered() {
					row.Background(colRowHover)
				}
				row.Children(func() {
					ui.Row(c).Grow(1).MinWidth(140).Gap(8).AlignItems(ui.Center).Children(func() {
						ico := icoFolder
						if rule.Type == model.RuleFile {
							ico = icoFile
						}
						ui.Icon(c, ico).Size(iconSizeMd, iconSizeMd).TextColor(colMuted).Shrink(0)
						ui.Text(c, rule.Name).FontSize(13).FontWeight(500).TextColor(colInk).SingleLine().Ellipsis("…")
					})

					typeLbl := "目录"
					if rule.Type == model.RuleFile {
						typeLbl = "单文件"
					}
					ui.Text(c, typeLbl).Width(54).FontSize(12).TextColor(colSubtle).SingleLine()
					ui.Text(c, fmt.Sprintf("%d/%d", st.healthyTargets, st.enabledTargets)).Width(44).FontSize(12).TextColor(colMuted).FontFeatures("tnum").SingleLine()

					syncTxt := "—"
					if st.lastSync != nil {
						syncTxt = st.lastSync.Local().Format("15:04")
					}
					ui.Text(c, syncTxt).Width(58).FontSize(12).TextColor(colSubtle).FontFeatures("tnum").SingleLine()

					ui.Box(c).Width(88).AlignItems(ui.Start).Children(func() {
						if !rule.Enabled {
							statusPill(c, "st-"+rule.ID, "已停用", colIdleBg, colIdleFg, colIdleDot, false)
						} else {
							lbl, bg, fg, dot, pulse := targetPillStyle(model.SyncTarget{Enabled: true, Status: st.status})
							statusPill(c, "st-"+rule.ID, lbl, bg, fg, dot, pulse)
						}
					})

					ui.Row(c).Width(58).Justify(ui.End).AlignItems(ui.Center).Children(func() {
						if st.cbTargetID != "" && rule.Enabled {
							bp := ui.ButtonBase(c.Key("dash-bp-"+rule.ID)).Height(controlSm).Padding(0, 9).Radius(radiusBtn).Background(colWarnBg).Cursor(ui.CursorPointer)
							if bp.Hovered() {
								bp.Background(colWarnHoverBg)
							}
							bp.Children(func() {
								ui.Text(c, "放行").FontSize(12).FontWeight(600).TextColor(colWarnFg).SingleLine()
							})
							if bp.Clicked() {
								u.Sched.BypassAndSyncTarget(rule.ID, st.cbTargetID)
								u.logSystem(model.LogWarn, "放行规则「%s」目标「%s」的熔断保护", rule.Name, st.cbTargetLabel)
								u.setNotice("已放行熔断保护并重新同步: "+st.cbTargetLabel, false)
							}
						} else {
							if smallBtn(c, "dash-sync-"+rule.ID, "同步", nil, !rule.Enabled).Clicked() {
								u.Sched.SyncRule(rule.ID)
								u.setNotice("已触发同步: "+rule.Name, false)
							}
						}
					})
				})
			}
		})
	})
}
