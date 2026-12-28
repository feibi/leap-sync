package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"leap-sync/internal/model"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (u *AppUI) viewRules(c *ui.Context) {
	rules, _, _, settings, _, _, _ := u.snapshot()
	presets := settings.CustomClouds
	visibleRules := filteredRules(rules, u.searchQuery)

	// Sticky toolbar with the app's ONLY search input (scoped strictly to Rules).
	ui.Row(c).Padding(spaceGap, spacePage, 12, spacePage).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Row(c).
			MaxWidth(280).
			Grow(1).
			Height(controlH).
			Padding(0, 11).
			Gap(7).
			Radius(radiusBtn).
			Background(colCardBg).
			Border(1, colCardBorder).
			AlignItems(ui.Center).
			Children(func() {
				ui.Icon(c, icoSearch).Size(14, 14).TextColor(colUnit).Shrink(0)
				ui.TextInputBase(c.Key("rules-search"), &u.searchQuery).
					Grow(1).
					FontSize(13).
					TextColor(colInk).
					Placeholder("搜索规则名、路径或网盘…")
				if strings.TrimSpace(u.searchQuery) != "" {
					clr := ui.ButtonBase(c.Key("clear-rules-search")).Padding(3).Radius(radiusPill).Cursor(ui.CursorPointer)
					if clr.Hovered() {
						clr.Background(colInsetBg)
					}
					clr.Children(func() {
						ui.Icon(c, icoClose).Size(iconSizeSm, iconSizeSm).TextColor(colMuted)
					})
					if clr.Clicked() {
						u.searchQuery = ""
					}
				}
			})

		ui.Text(c, fmt.Sprintf("共 %d 条", len(visibleRules))).
			FontSize(12).TextColor(colMuted).FontFeatures("tnum").SingleLine()
		ui.Spacer(c)

		if secondaryBtn(c, "goto-preset-settings", "管理预设网盘", icoCloud, false).Clicked() {
			u.switchTab("settings")
		}
		if secondaryBtn(c, "new-file-rule", "单文件规则", icoPlus, false).Clicked() {
			u.openNewRuleForm(model.RuleFile)
		}
		if primaryBtn(c, "new-folder-rule", "目录规则", icoPlus, false).Clicked() {
			u.openNewRuleForm(model.RuleFolder)
		}
	})

	// Full-width Scroll keeps scrollbar flush against the rightmost window edge.
	ui.Scroll(c.Key("rules-scroll")).Grow(1).Fill().Children(func() {
		ui.Column(c).Gap(spaceGap).Padding(0, spacePage, spacePage, spacePage).FillWidth().Children(func() {
			if u.formOpen {
				u.viewRuleForm(c, presets)
			}

			if len(rules) == 0 && !u.formOpen {
				surfaceCard(c).Padding(40).Gap(12).Center().Children(func() {
					iconBadge(c, icoRules, colBrandSoft, colBrand, badgeMd)
					ui.Text(c, "暂无同步规则").FontSize(typeSection).Bold().TextColor(colInk)
					ui.Text(c, "点击右上角「目录规则」或「单文件规则」创建第一条双向同步规则").FontSize(13).TextColor(colSubtle)
				})
				return
			}

			shown := 0
			for _, r := range visibleRules {
				shown++
				if u.formOpen && u.editingRuleID != "" && r.ID == u.editingRuleID {
					continue
				}
				rule := r
				st := computeRuleStats(rule)
				surfaceCard(c).Key("manage-rule-"+rule.ID).FillWidth().Padding(spaceCard).Gap(spaceRow).Transition(fastPanelTransition).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ico := icoFolder
						typeLabel := "目录"
						badgeBg := colBrandSoft
						badgeFg := colBrand
						if rule.Type == model.RuleFile {
							ico = icoFile
							typeLabel = "单文件"
							badgeBg = colInsetBg
							badgeFg = colInk
						}
						iconBadge(c, ico, badgeBg, badgeFg, badgeMd)
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
								ui.Text(c, rule.Name).FontSize(15).Bold().TextColor(colInk).SingleLine()
								metaTag(c, typeLabel, colInsetBg, colMuted)
								metaTag(c, fmt.Sprintf("%d 个目标", len(rule.Targets)), colInsetBg, colMuted)
								if !rule.Enabled {
									statusPill(c, "dis-"+rule.ID, "已停用", colIdleBg, colIdleFg, colIdleDot, false)
								}
							})
							ui.Text(c, "源路径: "+rule.SourcePath).FontSize(12).TextColor(colSubtle).SingleLine().Ellipsis("…")
						})

						// Clear action hierarchy: quiet ghost toggle/delete, single bordered Edit
						toggleLabel := "停用"
						if !rule.Enabled {
							toggleLabel = "启用"
						}
						if ghostBtn(c, "toggle-"+rule.ID, toggleLabel, nil, colMuted, colInsetBg).Clicked() {
							nextEnabled := !rule.Enabled
							go func() {
								if err := u.Store.SetRuleEnabled(rule.ID, nextEnabled); err != nil {
									u.setNotice("更新失败: "+err.Error(), true)
									return
								}
								_ = u.Sched.ReloadWatchers()
								if nextEnabled {
									u.logSystem(model.LogInfo, "启用同步规则「%s」", rule.Name)
								} else {
									u.logSystem(model.LogInfo, "停用同步规则「%s」", rule.Name)
								}
								u.Reload()
							}()
						}

						if smallBtn(c, "edit-"+rule.ID, "编辑", icoEdit, false).Clicked() {
							u.openEditRuleForm(rule)
						}

						if ghostBtn(c, "del-"+rule.ID, "删除", icoTrash, colErrFg, colErrBg).Clicked() {
							go func() {
								res, err := mygo.Dialog.Message(mygo.MessageOptions{
									Parent:             u.Win,
									Type:               mygo.MessageWarning,
									Title:              "删除规则",
									Message:            "确定删除规则「" + rule.Name + "」？",
									Detail:             "仅移除同步规则与本地快照，不会删除网盘或本地实际文件。",
									Buttons:            []string{"取消", "删除"},
									CancelButton:       0,
									DestructiveButtons: []int{1},
								})
								if err != nil || res.Button != 1 {
									return
								}
								if err := u.Store.DeleteRule(rule.ID); err != nil {
									u.setNotice("删除失败: "+err.Error(), true)
									return
								}
								_ = u.Sched.ReloadWatchers()
								u.logSystem(model.LogWarn, "删除同步规则「%s」", rule.Name)
								u.setNotice("已删除规则: "+rule.Name, false)
								u.Reload()
							}()
						}
					})

					// Hairline-divided target rows directly inside the rule card (no nested box)
					if len(rule.Targets) > 0 {
						ui.Box(c).FillWidth().Height(1).Background(colDivider)
						groupedList(c).Children(func() {
							for i, tgt := range rule.Targets {
								if i > 0 {
									ui.Box(c).FillWidth().Height(1).Background(colDivider)
								}
								target := tgt
								lbl, bg, fg, dot, pulse := targetPillStyle(target)
								row := ui.Row(c).Key("rm-tgt-row-"+target.ID).Padding(9, 4).Gap(10).Radius(radiusBtn).AlignItems(ui.Center)
								if row.Hovered() {
									row.Background(colRowHover)
								}
								row.Children(func() {
									renderTargetIcon(c, target.Label, target.TargetPath, u.Roots, presets, iconSizeCloud)
									ui.Text(c, target.Label).Width(116).Shrink(0).FontSize(13).FontWeight(500).TextColor(colInk).SingleLine().Ellipsis("…")
									ui.Text(c, target.TargetPath).Grow(1).MinWidth(0).FontSize(12).TextColor(colSubtle).SingleLine().Ellipsis("…")
									if target.Status == model.StatusCircuitBreaker && rule.Enabled && target.Enabled {
										bp := ui.ButtonBase(c.Key("rule-bp-"+target.ID)).Height(controlSm).Padding(0, 10).Radius(radiusBtn).Background(colWarnBg).Cursor(ui.CursorPointer)
										if bp.Hovered() {
											bp.Background(colWarnHoverBg)
										}
										bp.Children(func() {
											ui.Text(c, "确认放行").FontSize(12).FontWeight(600).TextColor(colWarnFg)
										})
										if bp.Clicked() {
											u.Sched.BypassAndSyncTarget(rule.ID, target.ID)
											u.logSystem(model.LogWarn, "放行规则「%s」目标「%s」的熔断保护", rule.Name, target.Label)
											u.setNotice("已放行熔断保护并重新同步: "+target.Label, false)
										}
									}
									statusPill(c, "r-st-"+target.ID, lbl, bg, fg, dot, pulse)
								})
							}
						})
					}

					if len(rule.IgnorePatterns) > 0 || st.lastSync != nil {
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							if len(rule.IgnorePatterns) > 0 {
								ui.Text(c, "额外忽略: "+strings.Join(rule.IgnorePatterns, ", ")).FontSize(12).TextColor(colUnit).SingleLine()
							}
							ui.Spacer(c)
							if st.lastSync != nil {
								ui.Text(c, "最近同步: "+st.lastSync.Local().Format("2006-01-02 15:04:05")).FontSize(12).TextColor(colUnit).FontFeatures("tnum").SingleLine()
							}
						})
					}
				})
			}

			if len(visibleRules) == 0 && !u.formOpen && shown == 0 {
				surfaceCard(c).Padding(28).Center().Children(func() {
					ui.Text(c, "没有匹配搜索条件的规则").FontSize(13).TextColor(colMuted)
				})
			}
		})
	})
}

func (u *AppUI) viewRuleForm(c *ui.Context, presets []model.CustomCloudPreset) {
	title := "新建同步规则"
	if u.editingRuleID != "" {
		title = "编辑同步规则"
	}
	isDir := u.formTypeIdx == 0
	srcPlaceholder := "选择本地源目录"
	if !isDir {
		srcPlaceholder = "选择本地源文件（目标端自动保留同名文件）"
	}

	editCard(c, "rule-form").Padding(spaceCard).Gap(spaceGap).Transition(fastPanelTransition).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			iconBadge(c, icoRules, colBrandSoft, colBrand, badgeMd)
			ui.Text(c, title).FontSize(typeSection).Bold().TextColor(colInk)
			ui.Spacer(c)
			ui.Checkbox(c.Key("form-enabled"), &u.formEnabled, "启用此规则")
		})

		ui.Box(c).FillWidth().Height(1).Background(colDivider)

		ui.Column(c).Gap(spaceRow).Children(func() {
			formFieldRow(c, "规则类型", func() {
				pillSegmented(c, "form-type-seg", &u.formTypeIdx, "目录同步", "单文件同步")
			})

			formFieldRow(c, "规则名称", func() {
				ui.TextInput(c.Key("form-name"), &u.formName).Grow(1).Height(controlH).Placeholder("例如：dotfiles 或 settings")
			})

			formFieldRow(c, "源路径", func() {
				ui.TextInput(c.Key("form-source"), &u.formSource).Grow(1).Height(controlH).Placeholder(srcPlaceholder)
				if secondaryBtn(c, "pick-source", "选择…", nil, false).Clicked() {
					pickDir := isDir
					dialogTitle := "选择源目录"
					if !pickDir {
						dialogTitle = "选择源文件"
					}
					go func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
							Parent:    u.Win,
							Title:     dialogTitle,
							Directory: pickDir,
						})
						if err == nil && len(paths) > 0 {
							u.mu.Lock()
							u.formSource = paths[0]
							u.mu.Unlock()
							if u.Win != nil {
								u.Win.Invalidate()
							}
						}
					}()
				}
			})

			if isDir {
				formFieldRow(c, "额外忽略", func() {
					ui.TextInput(c.Key("form-ignores"), &u.formIgnores).Grow(1).Height(controlH).Placeholder("逗号分隔，如：*.log, node_modules, .cache")
				})
			}
		})

		ui.Box(c).FillWidth().Height(1).Background(colDivider)

		inlineChoices, moreChoices := u.buildDriveQuickChoices(presets)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			headerTxt := "同步目标目录（1 对 N）"
			if !isDir {
				headerTxt = "目标目录（1 对 N · 自动保留源文件名）"
			}
			ui.Text(c, headerTxt).FontSize(13).Bold().TextColor(colInk)
			if textLinkBtn(c, "form-goto-presets", "管理预设 →").Clicked() {
				u.switchTab("settings")
			}
			ui.Spacer(c)

			for _, ch := range inlineChoices {
				choice := ch
				pid := ""
				if choice.preset != nil {
					pid = choice.preset.ID
				}
				cloudQuickChipChoice(c, "quick-"+string(choice.kind), choice, func() {
					u.addPresetTarget(pid, choice.label, choice.rootPath)
				})
			}

			if len(moreChoices) > 0 {
				moreBtn := ui.ButtonBase(c.Key("quick-more-drives")).
					Height(controlSm).
					Padding(0, 10).
					Gap(5).
					Radius(radiusBtn).
					Background(colCardBg).
					Border(1, colCardBorder).
					Cursor(ui.CursorPointer)
				if moreBtn.Hovered() || u.moreDrivesOpen {
					moreBtn.Background(colRowHover).Border(1, colBorderStrong)
				}
				moreBtn.Children(func() {
					ui.Text(c, "更多").FontSize(12).FontWeight(500).TextColor(colInk).SingleLine()
					ui.Icon(c, icoChevronDown).Size(iconSizeSm, iconSizeSm).TextColor(colMuted)
				})
				if moreBtn.Clicked() {
					u.moreDrivesOpen = !u.moreDrivesOpen
				}

				ui.PopoverBase(c, moreBtn, &u.moreDrivesOpen, func(panel ui.Element) {
					panel.
						MarginTop(6).
						MinWidth(240).
						Padding(6).
						Gap(2).
						Radius(radiusCtrl).
						Background(colCardBg).
						Border(1, colCardBorder).
						Shadow(0, 8, 24, 0, colPopShadow)
					for _, ch := range moreChoices {
						choice := ch
						pid := ""
						if choice.preset != nil {
							pid = choice.preset.ID
						}
						item := ui.ButtonBase(c.Key("more-drive-"+string(choice.kind))).
							FillWidth().
							Padding(8, 10).
							Gap(9).
							Radius(radiusBtn).
							Cursor(ui.CursorPointer)
						if item.Hovered() {
							item.Background(colRowHover)
						}
						item.Children(func() {
							ui.Icon(c, icoPlus).Size(iconSizeSm, iconSizeSm).TextColor(colMuted).Shrink(0)
							if choice.preset != nil {
								renderPresetIcon(c, *choice.preset, iconSizeCloud)
							} else {
								renderCloudIcon(c, choice.kind, iconSizeCloud)
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								ui.Text(c, choice.label).FontSize(13).FontWeight(600).TextColor(colInk).SingleLine()
								ui.Text(c, choice.rootPath).FontSize(11).TextColor(colUnit).SingleLine().Ellipsis("…")
							})
						})
						if item.Clicked() {
							u.addPresetTarget(pid, choice.label, choice.rootPath)
							u.moreDrivesOpen = false
						}
					}
				})
			}

			addCustom := ui.ButtonBase(c.Key("add-target-row")).Height(controlSm).Padding(0, 10).Gap(5).Radius(radiusBtn).Background(colInsetBg).Cursor(ui.CursorPointer)
			if addCustom.Hovered() {
				addCustom.Background(colChipHover)
			}
			addCustom.Children(func() {
				ui.Icon(c, icoPlus).Size(iconSizeSm, iconSizeSm).TextColor(colInk)
				ui.Text(c, "自定义目标").FontSize(12).FontWeight(500).TextColor(colInk).SingleLine()
			})
			if addCustom.Clicked() {
				u.formTargets = append(u.formTargets, targetFormRow{
					label:  fmt.Sprintf("目标 %d", len(u.formTargets)+1),
					enable: true,
				})
			}
		})

		srcBase := ""
		if !isDir && strings.TrimSpace(u.formSource) != "" {
			srcBase = filepath.Base(strings.TrimSpace(u.formSource))
		}

		// Clean hairline-divided inset target group (no heavy outer box border inside bordered editCard)
		removeIdx := -1
		groupedList(c).Children(func() {
			for i := range u.formTargets {
				idx := i
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(colDivider)
				}
				rowSnap := u.formTargets[idx]
				var boundPreset *model.CustomCloudPreset
				if rowSnap.presetID != "" {
					for pi := range presets {
						if presets[pi].ID == rowSnap.presetID {
							cp := presets[pi]
							boundPreset = &cp
							break
						}
					}
				}
				isPresetLocked := boundPreset != nil

				pathPlaceholder := "目标目录路径"
				if !isDir {
					pathPlaceholder = "选择目标目录（自动同步源文件名）"
				}
				ui.Column(c.Key(fmt.Sprintf("form-tgt-wrap-%d", idx))).Padding(10, 12).Gap(5).Children(func() {
					ui.Row(c.Key(fmt.Sprintf("form-tgt-%d", idx))).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Checkbox(c.Key(fmt.Sprintf("form-tgt-en-%d", idx)), &u.formTargets[idx].enable, "")
						ui.Box(c).Width(18).Center().Shrink(0).Children(func() {
							ui.Text(c, fmt.Sprintf("%d", idx+1)).FontSize(12).FontWeight(600).TextColor(colUnit).FontFeatures("tnum")
						})

						if isPresetLocked {
							// Generous width (152px) so "Google Drive" renders completely without ellipsis
							ui.Row(c).
								Width(152).
								Height(controlH).
								Padding(0, 10).
								Gap(7).
								Shrink(0).
								Radius(radiusBtn).
								Background(colCardBg).
								Border(1, colCardBorder).
								AlignItems(ui.Center).
								Tooltip("预设网盘名称与图标请在「设置」中统一维护").
								Children(func() {
									renderPresetIcon(c, *boundPreset, iconSizeCloud)
									ui.Text(c, boundPreset.Name).Grow(1).MinWidth(0).FontSize(12).FontWeight(600).TextColor(colInk).SingleLine().Ellipsis("…")
									ui.Icon(c, icoLock).Size(iconSizeSm, iconSizeSm).TextColor(colUnit).Shrink(0)
								})
						} else {
							ui.Row(c).Width(152).Gap(7).AlignItems(ui.Center).Shrink(0).Children(func() {
								renderTargetIcon(c, u.formTargets[idx].label, u.formTargets[idx].path, u.Roots, presets, iconSizeCloud)
								ui.TextInput(c.Key(fmt.Sprintf("form-tgt-lbl-%d", idx)), &u.formTargets[idx].label).Grow(1).MinWidth(0).Height(controlH).Placeholder("标签名")
							})
						}

						ui.TextInput(c.Key(fmt.Sprintf("form-tgt-path-%d", idx)), &u.formTargets[idx].path).Grow(1).Height(controlH).Placeholder(pathPlaceholder)
						if secondaryBtn(c, fmt.Sprintf("pick-tgt-%d", idx), "选择目录…", nil, false).Clicked() {
							defaultDir := resolveTargetDefaultDir(rowSnap, u.Roots, presets)
							go func() {
								paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
									Parent:            u.Win,
									Title:             "选择目标目录",
									DefaultPath:       defaultDir,
									Directory:         true,
									CreateDirectories: true,
								})
								if err == nil && len(paths) > 0 {
									u.mu.Lock()
									if idx < len(u.formTargets) {
										u.formTargets[idx].path = paths[0]
									}
									u.mu.Unlock()
									if u.Win != nil {
										u.Win.Invalidate()
									}
								}
							}()
						}
						rmBtn := ui.ButtonBase(c.Key(fmt.Sprintf("rm-tgt-%d", idx))).Size(controlSm, controlSm).Radius(radiusBtn).Cursor(ui.CursorPointer).Disabled(len(u.formTargets) <= 1)
						if rmBtn.Hovered() && len(u.formTargets) > 1 {
							rmBtn.Background(colErrBg)
						}
						rmBtn.Children(func() {
							clr := colMuted
							if len(u.formTargets) <= 1 {
								clr = colTrack
							}
							ui.Icon(c, icoTrash).Size(14, 14).TextColor(clr)
						})
						if rmBtn.Clicked() {
							removeIdx = idx
						}
					})
					if !isDir && srcBase != "" && strings.TrimSpace(u.formTargets[idx].path) != "" {
						preview := strings.TrimSpace(u.formTargets[idx].path)
						if filepath.Base(preview) != srcBase {
							preview = filepath.Join(preview, srcBase)
						}
						ui.Text(c, "↳ 将同步为: "+preview).FontSize(12).TextColor(colUnit).SingleLine().Ellipsis("…")
					}
				})
			}
		})
		if removeIdx >= 0 {
			u.formTargets = append(u.formTargets[:removeIdx], u.formTargets[removeIdx+1:]...)
		}

		ui.Box(c).FillWidth().Height(1).Background(colDivider)

		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if secondaryBtn(c, "cancel-rule-form", "取消", nil, false).Clicked() {
				u.formOpen = false
				u.editingRuleID = ""
			}
			if primaryBtn(c, "save-rule-form", "保存规则", nil, false).Clicked() {
				u.saveRuleForm()
			}
		})
	})
}

func formFieldRow(c *ui.Context, label string, content func()) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(84).Shrink(0).FontSize(13).FontWeight(500).TextColor(colInk).SingleLine()
		ui.Row(c).Grow(1).Gap(8).AlignItems(ui.Center).Children(content)
	})
}

// cloudQuickChipChoice renders the "+" sign BEFORE the cloud/preset icon and label.
func cloudQuickChipChoice(c *ui.Context, key string, ch driveQuickChoice, onClick func()) {
	btn := ui.ButtonBase(c.Key(key)).
		Height(controlSm).
		Padding(0, 10).
		Gap(5).
		Radius(radiusBtn).
		Background(colCardBg).
		Border(1, colCardBorder).
		Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(colRowHover).Border(1, colBorderStrong)
	}
	btn.Children(func() {
		ui.Icon(c, icoPlus).Size(iconSizeSm, iconSizeSm).TextColor(colMuted).Shrink(0)
		if ch.preset != nil {
			renderPresetIcon(c, *ch.preset, iconSizeCloud)
		} else {
			renderCloudIcon(c, ch.kind, iconSizeCloud)
		}
		ui.Text(c, ch.label).FontSize(12).FontWeight(500).TextColor(colInk).SingleLine()
	})
	if btn.Clicked() {
		onClick()
	}
}

func (u *AppUI) saveRuleForm() {
	name := strings.TrimSpace(u.formName)
	src := strings.TrimSpace(u.formSource)
	if name == "" || src == "" {
		u.setNotice("请填写规则名称与源路径", true)
		return
	}
	isEdit := u.editingRuleID != ""
	var targets []model.SyncTarget
	for _, row := range u.formTargets {
		p := strings.TrimSpace(row.path)
		if p == "" {
			continue
		}
		lbl := strings.TrimSpace(row.label)
		if row.presetID != "" {
			for _, pr := range u.settings.CustomClouds {
				if pr.ID == row.presetID {
					lbl = pr.Name
					break
				}
			}
		}
		if lbl == "" {
			lbl = "目标"
		}
		targets = append(targets, model.SyncTarget{
			ID:         row.id,
			Label:      lbl,
			TargetPath: p,
			Enabled:    row.enable,
		})
	}
	if len(targets) == 0 {
		u.setNotice("请至少填写一个目标目录", true)
		return
	}

	var ignores []string
	for _, part := range strings.Split(u.formIgnores, ",") {
		if p := strings.TrimSpace(part); p != "" {
			ignores = append(ignores, p)
		}
	}
	rtype := model.RuleFolder
	if u.formTypeIdx == 1 {
		rtype = model.RuleFile
	}

	rule := model.SyncRule{
		ID:             u.editingRuleID,
		Name:           name,
		Type:           rtype,
		SourcePath:     src,
		IgnorePatterns: ignores,
		Enabled:        u.formEnabled,
		Targets:        targets,
	}

	go func() {
		saved, err := u.Store.UpsertRule(rule)
		if err != nil {
			u.setNotice("保存规则失败: "+err.Error(), true)
			return
		}
		_ = u.Sched.ReloadWatchers()
		if saved.Enabled {
			u.Sched.SyncRule(saved.ID)
		}
		if isEdit {
			u.logSystem(model.LogInfo, "编辑同步规则「%s」（%d 个目标）", saved.Name, len(saved.Targets))
		} else {
			u.logSystem(model.LogInfo, "新建同步规则「%s」（%d 个目标）", saved.Name, len(saved.Targets))
		}
		u.mu.Lock()
		u.formOpen = false
		u.editingRuleID = ""
		u.mu.Unlock()
		u.setNotice("规则已保存并开始同步: "+saved.Name, false)
		u.Reload()
	}()
}
