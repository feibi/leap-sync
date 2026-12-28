package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"leap-sync/internal/model"
	"leap-sync/internal/store"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
)

func (u *AppUI) viewSettings(c *ui.Context) {
	rules, _, _, settings, _, _, _ := u.snapshot()

	// Full-width Scroll keeps scrollbar flush against the rightmost window edge.
	ui.Scroll(c.Key("settings-scroll")).Grow(1).Fill().Children(func() {
		ui.Column(c).Gap(spaceGap).Padding(spaceGap, spacePage, spacePage, spacePage).FillWidth().Children(func() {
			// General, power/idle auto-pause, & safety circuit breaker settings
			surfaceCard(c).Padding(spaceCard).Gap(spaceGap).Transition(fastPanelTransition).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					iconBadge(c, icoShieldCheck, colBrandSoft, colBrand, badgeMd)
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "常规与安全保护").FontSize(typeSection).Bold().TextColor(colInk)
						ui.Text(c, "控制开机自启、休眠/空闲暂停及误删熔断阈值").FontSize(12).TextColor(colSubtle)
					})
				})

				ui.Box(c).FillWidth().Height(1).Background(colDivider)
				groupedList(c).Children(func() {
					// Launch at login switch row
					u.switchSettingRow(c, "set-login-sw", icoHome, colInsetBg, colInk,
						"开机自动启动",
						"登录系统后自动启动并常驻菜单栏 / 系统托盘",
						&u.setStartAtLogin,
						func(next bool) {
							go func() {
								cfg, _ := u.Store.GetSettings()
								cfg.StartAtLogin = next
								loginWarn := ""
								if err := mygo.App.SetOpenAtLogin(next); err != nil {
									loginWarn = "（需在打包后的正式应用中生效）"
								}
								if err := u.Store.SaveSettings(cfg); err != nil {
									u.setNotice("保存开机自启失败: "+err.Error(), true)
									return
								}
								u.logSystem(model.LogInfo, "切换开机自启: %v", next)
								u.setNotice("已更新开机自启"+loginWarn, false)
								u.Reload()
							}()
						},
					)

					ui.Box(c).FillWidth().Height(1).Background(colDivider)

					// Sleep / lock / idle auto-pause switch row
					u.switchSettingRow(c, "set-sleep-idle-sw", icoMoon, colCyanSoft, colCyanFg,
						"电脑休眠或长时间未操作暂停同步",
						"系统休眠、锁屏或键鼠无操作达到阈值时自动暂停，恢复后自动继续同步",
						&u.setPauseOnSleepOrIdle,
						func(next bool) {
							u.persistSleepPauseToggle(next)
						},
					)

					// Conditional idle threshold input shown only when switch is ON
					if u.setPauseOnSleepOrIdle {
						ui.Row(c).Key("set-idle-threshold-row").Padding(10, 14, 12, 54).Gap(10).Background(colInsetBg).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "空闲暂停阈值").FontSize(13).FontWeight(500).TextColor(colInk).SingleLine()
							ui.TextInput(c.Key("set-idle-minutes"), &u.setIdlePauseMinStr).Width(72).Height(controlSm + 2).FontFeatures("tnum")
							ui.Text(c, "分钟（默认 15 分钟，范围 1 – 240）").FontSize(12).TextColor(colMuted).SingleLine()
						})
					}
				})

				ui.Box(c).FillWidth().Height(1).Background(colDivider)

				ui.Column(c).Gap(spaceRow).Children(func() {
					settingFieldRow(c, "定时扫描间隔（秒）", &u.setIntervalStr, "默认 30 秒，最低 5 秒；当前值显示在左下角状态栏")
					settingFieldRow(c, "熔断删除数量阈值", &u.setCBCountStr, "单次删除达到此数量且超过占比阈值时触发熔断")
					settingFieldRow(c, "熔断删除占比阈值", &u.setCBRatioStr, "范围 0.05 – 1.00，默认 0.50")
				})

				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Spacer(c)
					if primaryBtn(c, "save-settings", "保存参数设置", nil, false).Clicked() {
						u.saveSettings()
					}
				})
			})

			// Custom preset cloud drives card
			u.renderPresetCloudsCard(c, rules, settings.CustomClouds)
		})
	})
}

func (u *AppUI) switchSettingRow(c *ui.Context, key string, ico *ui.SVG, bg, fg ui.Color, title, desc string, on *bool, onChange func(bool)) {
	prev := *on
	row := ui.Row(c).Key("row-"+key).Padding(13, 4).Gap(12).Radius(radiusBtn).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(colRowHover)
	}
	row.Children(func() {
		iconBadge(c, ico, bg, fg, badgeSm)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(colInk).SingleLine()
			ui.Text(c, desc).FontSize(12).TextColor(colSubtle)
		})
		ui.Switch(c.Key(key), on)
	})
	if *on != prev && onChange != nil {
		onChange(*on)
	}
}

func (u *AppUI) persistSleepPauseToggle(enabled bool) {
	idleMin, err := strconv.Atoi(strings.TrimSpace(u.setIdlePauseMinStr))
	if err != nil || idleMin < 1 || idleMin > 240 {
		idleMin = 15
		u.setIdlePauseMinStr = "15"
	}
	go func() {
		cfg, _ := u.Store.GetSettings()
		cfg.PauseOnSleepOrIdle = enabled
		cfg.IdlePauseMinutes = idleMin
		if err := u.Store.SaveSettings(cfg); err != nil {
			u.setNotice("保存电源策略失败: "+err.Error(), true)
			return
		}
		if u.OnPowerSettingChanged != nil {
			u.OnPowerSettingChanged()
		}
		if enabled {
			u.logSystem(model.LogInfo, "已开启休眠/空闲暂停同步（空闲阈值 %d 分钟）", idleMin)
			u.setNotice(fmt.Sprintf("已开启休眠/空闲自动暂停（空闲 %d 分钟）", idleMin), false)
		} else {
			u.logSystem(model.LogInfo, "已关闭休眠/空闲暂停同步")
			u.setNotice("已关闭休眠/空闲自动暂停", false)
		}
		u.Reload()
	}()
}

func settingFieldRow(c *ui.Context, label string, val *string, hint string) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(156).Shrink(0).FontSize(13).FontWeight(500).TextColor(colInk).SingleLine()
		ui.TextInput(c.Key("set-input-"+label), val).Width(104).Height(controlH).FontFeatures("tnum")
		ui.Text(c, hint).Grow(1).MinWidth(0).FontSize(12).TextColor(colSubtle).LineHeight(1.4)
	})
}

func (u *AppUI) renderPresetCloudsCard(c *ui.Context, rules []model.SyncRule, presets []model.CustomCloudPreset) {
	surfaceCard(c).Padding(spaceCard).Gap(spaceGap).Transition(fastPanelTransition).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			iconBadge(c, icoCloud, colBrandSoft, colBrand, badgeMd)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "预设网盘管理").FontSize(typeSection).Bold().TextColor(colInk)
				ui.Text(c, "所有常用网盘（含默认三大网盘）均在此统一维护，修改后关联规则将同步更新").FontSize(12).TextColor(colSubtle)
			})
			if primaryBtn(c, "add-preset-cloud", "添加预设网盘", icoPlus, false).Clicked() {
				u.openNewPresetForm()
			}
		})

		if u.presetFormOpen && u.editingPresetID == "" {
			u.viewPresetForm(c, rules, presets)
		}

		if len(presets) == 0 && !u.presetFormOpen {
			ui.Row(c).Padding(16).Radius(radiusCtrl).Background(colInsetBg).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "尚未配置预设网盘，点击右上角「添加预设网盘」新增 OneDrive、Google Drive、Dropbox、NAS 等").FontSize(12).TextColor(colMuted)
			})
			return
		}

		if len(presets) > 0 {
			ui.Box(c).FillWidth().Height(1).Background(colDivider)
			groupedList(c).Children(func() {
				for i, item := range presets {
					p := item
					if i > 0 {
						ui.Box(c).FillWidth().Height(1).Background(colDivider)
					}
					if u.presetFormOpen && u.editingPresetID == p.ID {
						ui.Box(c).Padding(8, 0).Children(func() {
							u.viewPresetForm(c, rules, presets)
						})
						continue
					}
					exists := false
					if info, err := os.Stat(p.RootPath); err == nil && info.IsDir() {
						exists = true
					}
					dot := colIdleDot
					stText := "未探测"
					stColor := colUnit
					if exists {
						dot = colSuccessDot
						stText = "就绪"
						stColor = colSuccessFg
					}
					usedRules, usedTargets := countPresetUsage(rules, p)

					row := ui.Row(c).Key("preset-row-"+p.ID).Padding(10, 4).Gap(10).Radius(radiusBtn).AlignItems(ui.Center)
					if row.Hovered() {
						row.Background(colRowHover)
					}
					row.Children(func() {
						renderPresetIcon(c, p, iconSizeCloudLg)
						ui.Column(c).Width(132).Shrink(0).Gap(1).Children(func() {
							ui.Text(c, p.Name).FontSize(13).FontWeight(500).TextColor(colInk).SingleLine().Ellipsis("…")
							if usedRules > 0 {
								ui.Text(c, fmt.Sprintf("%d 条规则使用 (%d 目标)", usedRules, usedTargets)).FontSize(11).TextColor(colSubtle).FontFeatures("tnum").SingleLine()
							} else {
								ui.Text(c, "未被规则使用").FontSize(11).TextColor(colUnit).SingleLine()
							}
						})
						ui.Text(c, p.RootPath).Grow(1).MinWidth(0).FontSize(12).TextColor(colSubtle).SingleLine().Ellipsis("…")

						ui.Row(c).Width(66).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
							ui.Box(c).Size(6, 6).Radius(radiusPill).Background(dot)
							ui.Text(c, stText).FontSize(12).TextColor(stColor).SingleLine()
						})

						// Clear action hierarchy: quiet Copy, single bordered Edit, quiet Delete icon
						if ghostBtn(c, "copy-preset-"+p.ID, "复制", icoCopy, colMuted, colInsetBg).Clicked() {
							c.WriteClipboard(p.RootPath)
							u.setNotice("已复制路径: "+p.RootPath, false)
						}

						if smallBtn(c, "edit-preset-"+p.ID, "编辑", icoEdit, false).Clicked() {
							u.openEditPresetForm(p)
						}

						dBtn := ui.ButtonBase(c.Key("del-preset-"+p.ID)).Size(controlSm, controlSm).Radius(radiusBtn).Cursor(ui.CursorPointer).Shrink(0)
						if dBtn.Hovered() {
							dBtn.Background(colErrBg)
						}
						dBtn.Children(func() {
							ui.Icon(c, icoTrash).Size(iconSizeSm, iconSizeSm).TextColor(colErrFg)
						})
						if dBtn.Clicked() {
							u.deletePresetWithConfirm(p, rules)
						}
					})
				}
			})
		}
	})
}

func (u *AppUI) viewPresetForm(c *ui.Context, rules []model.SyncRule, presets []model.CustomCloudPreset) {
	title := "新增预设网盘"
	if u.editingPresetID != "" {
		title = "编辑预设网盘"
	}
	preview := model.CustomCloudPreset{
		Name:     u.presetName,
		IconKey:  u.presetIconKey,
		IconPath: u.presetIconPath,
	}
	hasIcon := strings.TrimSpace(u.presetIconKey) != "" || strings.TrimSpace(u.presetIconPath) != ""

	// Inline borderless form inside the parent preset card (no nested bordered card!)
	ui.Column(c).Key("preset-form").Padding(14, 12).Gap(spaceRow + 2).Radius(radiusCtrl).Background(colInsetBg).Transition(fastPanelTransition).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(14).Bold().TextColor(colInk)
			if u.editingPresetID != "" {
				metaTag(c, "修改将同步更新关联规则", colBrandSoft, colBrand)
			}
		})

		formFieldRow(c, "网盘名称", func() {
			ui.TextInput(c.Key("preset-name"), &u.presetName).Grow(1).Height(controlH).Placeholder("例如：Dropbox、坚果云、群晖 NAS")
		})

		formFieldRow(c, "根路径", func() {
			ui.TextInput(c.Key("preset-root"), &u.presetRootPath).Grow(1).Height(controlH).Placeholder("选择该网盘的本地同步根目录")
			if secondaryBtn(c, "pick-preset-root", "选择目录…", nil, false).Clicked() {
				cur := strings.TrimSpace(u.presetRootPath)
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
						Parent:      u.Win,
						Title:       "选择预设网盘根路径",
						DefaultPath: cur,
						Directory:   true,
					})
					if err == nil && len(paths) > 0 {
						u.mu.Lock()
						u.presetRootPath = paths[0]
						u.mu.Unlock()
						if u.Win != nil {
							u.Win.Invalidate()
						}
					}
				}()
			}
		})

		ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
			ui.Text(c, "专属图标").Width(84).Padding(8, 0, 0, 0).Shrink(0).FontSize(13).FontWeight(500).TextColor(colInk).SingleLine()
			ui.Column(c).Grow(1).Gap(10).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
					if hasIcon {
						ui.Box(c).Size(controlH, controlH).Radius(radiusBtn).Background(colCardBg).Center().Shrink(0).Children(func() {
							renderPresetIcon(c, preview, iconSizeCloudLg)
						})
					} else {
						ui.Box(c).Size(controlH, controlH).Radius(radiusBtn).Background(colWarnBg).Border(1, colWarnBorder).Center().Shrink(0).Children(func() {
							ui.Text(c, "?").FontSize(14).Bold().TextColor(colWarnFg)
						})
					}

					lbl := "上传本地图片 / SVG…"
					if u.presetIconPath != "" {
						lbl = filepath.Base(u.presetIconPath)
					}
					if secondaryBtn(c, "pick-preset-icon", lbl, icoImage, false).Clicked() {
						go func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Parent: u.Win,
								Title:  "选择预设网盘图标（PNG / JPG / WebP / SVG）",
								Filters: []mygo.FileFilter{
									{Name: "图标图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "svg"}},
								},
							})
							if err == nil && len(paths) > 0 {
								u.mu.Lock()
								u.presetIconPath = paths[0]
								u.presetIconKey = ""
								u.mu.Unlock()
								if u.Win != nil {
									u.Win.Invalidate()
								}
							}
						}()
					}
					if !hasIcon {
						ui.Text(c, "请选择专属图标（不使用默认文件夹图标）").FontSize(12).TextColor(colWarnFg).SingleLine()
					}
				})

				ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
					for _, opt := range presetIconOptions {
						o := opt
						active := u.presetIconPath == "" && u.presetIconKey == o.Key
						chip := ui.ButtonBase(c.Key("preset-ico-"+o.Key)).
							Height(controlSm+4).
							Padding(0, 11).
							Gap(6).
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
							ui.Image(c, presetIconSVG(o.Key)).Size(16, 16).Shrink(0)
							tc := colInk
							w := 500
							if active {
								tc = colBrand
								w = 600
							}
							ui.Text(c, o.Label).FontSize(12).FontWeight(w).TextColor(tc).SingleLine().Ellipsis("…")
						})
						if chip.Clicked() {
							u.presetIconKey = o.Key
							u.presetIconPath = ""
						}
					}
				})
			})
		})

		ui.Box(c).FillWidth().Height(1).Background(colDivider)

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if secondaryBtn(c, "cancel-preset", "取消", nil, false).Clicked() {
				u.presetFormOpen = false
				u.editingPresetID = ""
			}
			if primaryBtn(c, "save-preset", "保存预设", nil, false).Clicked() {
				u.savePresetForm(rules, presets)
			}
		})
	})
}

func countPresetUsage(rules []model.SyncRule, p model.CustomCloudPreset) (ruleCount, targetCount int) {
	for _, r := range rules {
		matched := false
		for _, tgt := range r.Targets {
			if matchCustomPreset(tgt.Label, tgt.TargetPath, []model.CustomCloudPreset{p}) != nil {
				matched = true
				targetCount++
			}
		}
		if matched {
			ruleCount++
		}
	}
	return ruleCount, targetCount
}

func affectedRuleNames(rules []model.SyncRule, p model.CustomCloudPreset) []string {
	var names []string
	for _, r := range rules {
		for _, tgt := range r.Targets {
			if matchCustomPreset(tgt.Label, tgt.TargetPath, []model.CustomCloudPreset{p}) != nil {
				names = append(names, r.Name)
				break
			}
		}
	}
	return names
}

func (u *AppUI) openNewPresetForm() {
	u.presetFormOpen = true
	u.editingPresetID = ""
	u.presetName = ""
	u.presetRootPath = ""
	u.presetIconKey = ""
	u.presetIconPath = ""
}

func (u *AppUI) openEditPresetForm(p model.CustomCloudPreset) {
	u.presetFormOpen = true
	u.editingPresetID = p.ID
	u.presetName = p.Name
	u.presetRootPath = p.RootPath
	u.presetIconKey = p.IconKey
	u.presetIconPath = p.IconPath
}

func (u *AppUI) savePresetForm(rules []model.SyncRule, presets []model.CustomCloudPreset) {
	name := strings.TrimSpace(u.presetName)
	root := filepath.Clean(strings.TrimSpace(u.presetRootPath))
	iconKey := strings.TrimSpace(u.presetIconKey)
	iconPath := strings.TrimSpace(u.presetIconPath)
	editingID := u.editingPresetID

	if name == "" || strings.TrimSpace(u.presetRootPath) == "" {
		u.setNotice("请填写预设网盘名称与根路径", true)
		return
	}
	if iconKey == "" && iconPath == "" {
		u.setNotice("请为预设网盘选择一个专属图标或上传本地图片/SVG", true)
		return
	}

	var oldPreset *model.CustomCloudPreset
	if editingID != "" {
		for i := range presets {
			if presets[i].ID == editingID {
				cp := presets[i]
				oldPreset = &cp
				break
			}
		}
	}

	go func() {
		syncedRules := 0
		syncedTargets := 0
		if oldPreset != nil && (oldPreset.Name != name || filepath.Clean(oldPreset.RootPath) != root) {
			rCount, tCount := countPresetUsage(rules, *oldPreset)
			if rCount > 0 {
				names := affectedRuleNames(rules, *oldPreset)
				res, err := mygo.Dialog.Message(mygo.MessageOptions{
					Parent:       u.Win,
					Type:         mygo.MessageInfo,
					Title:        "同步更新关联规则",
					Message:      fmt.Sprintf("修改预设网盘「%s」将同步更新 %d 条规则（%d 个目标）", oldPreset.Name, rCount, tCount),
					Detail:       fmt.Sprintf("受影响规则：%s\n\n目标名称与根路径前缀将自动更新为新设置。", strings.Join(names, "、")),
					Buttons:      []string{"取消", "保存并同步"},
					CancelButton: 0,
				})
				if err != nil || res.Button != 1 {
					return
				}
			}
		}

		id := editingID
		if id == "" {
			id = uuid.NewString()
		}
		storedIconPath := ""
		if iconPath != "" {
			dbPath, err := store.DefaultDBPath()
			if err != nil {
				u.setNotice("保存图标目录失败: "+err.Error(), true)
				return
			}
			copied, err := copyPresetIconFile(iconPath, filepath.Join(filepath.Dir(dbPath), "cloud-icons"), id)
			if err != nil {
				u.setNotice("保存图标文件失败: "+err.Error(), true)
				return
			}
			storedIconPath = copied
		}

		cfg, _ := u.Store.GetSettings()
		entry := model.CustomCloudPreset{
			ID:       id,
			Name:     name,
			RootPath: root,
			IconKey:  iconKey,
			IconPath: storedIconPath,
		}
		replaced := false
		for i := range cfg.CustomClouds {
			if cfg.CustomClouds[i].ID == id {
				cfg.CustomClouds[i] = entry
				replaced = true
				break
			}
		}
		if !replaced {
			cfg.CustomClouds = append(cfg.CustomClouds, entry)
		}
		if err := u.Store.SaveSettings(cfg); err != nil {
			u.setNotice("保存预设网盘失败: "+err.Error(), true)
			return
		}

		// Sync all rules referencing the edited preset.
		if oldPreset != nil && (oldPreset.Name != name || filepath.Clean(oldPreset.RootPath) != root) {
			oldRootClean := filepath.Clean(oldPreset.RootPath)
			curRules, _ := u.Store.ListRules()
			for _, r := range curRules {
				changed := false
				for i := range r.Targets {
					tgt := &r.Targets[i]
					if matchCustomPreset(tgt.Label, tgt.TargetPath, []model.CustomCloudPreset{*oldPreset}) == nil {
						continue
					}
					if tgt.Label != name {
						tgt.Label = name
						changed = true
					}
					cleanPath := filepath.Clean(tgt.TargetPath)
					if oldRootClean != root && hasPathPrefix(cleanPath, oldRootClean) {
						rel := strings.TrimPrefix(cleanPath, oldRootClean)
						tgt.TargetPath = filepath.Clean(root + rel)
						changed = true
					}
					if changed {
						syncedTargets++
					}
				}
				if changed {
					if _, err := u.Store.UpsertRule(r); err == nil {
						syncedRules++
					}
				}
			}
			if syncedRules > 0 {
				_ = u.Sched.ReloadWatchers()
			}
		}

		if oldPreset != nil {
			if syncedRules > 0 {
				u.logSystem(model.LogInfo, "编辑预设网盘「%s → %s」，已同步更新 %d 条规则（%d 个目标）", oldPreset.Name, name, syncedRules, syncedTargets)
			} else {
				u.logSystem(model.LogInfo, "编辑预设网盘「%s」", name)
			}
		} else {
			u.logSystem(model.LogInfo, "新增预设网盘「%s」（%s）", name, root)
		}

		u.mu.Lock()
		u.presetFormOpen = false
		u.editingPresetID = ""
		u.mu.Unlock()
		msg := "已保存预设网盘: " + name
		if syncedRules > 0 {
			msg = fmt.Sprintf("已保存预设「%s」并同步更新 %d 条关联规则", name, syncedRules)
		}
		u.setNotice(msg, false)
		u.Reload()
	}()
}

func (u *AppUI) deletePresetWithConfirm(p model.CustomCloudPreset, rules []model.SyncRule) {
	rCount, tCount := countPresetUsage(rules, p)
	names := affectedRuleNames(rules, p)

	go func() {
		msg := fmt.Sprintf("确定移除预设网盘「%s」？", p.Name)
		detail := "仅移除预设配置，不会删除本地或网盘实际文件。"
		btnConfirm := "移除"
		if rCount > 0 {
			msg = fmt.Sprintf("预设网盘「%s」正在被 %d 条规则使用（%d 个目标）", p.Name, rCount, tCount)
			detail = fmt.Sprintf("受影响规则：%s\n\n移除后将一并删除这些规则中对应的同步目标（不会删除任何实际文件）。是否继续？", strings.Join(names, "、"))
			btnConfirm = "仍要移除并删除目标"
		}
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             u.Win,
			Type:               mygo.MessageWarning,
			Title:              "移除预设网盘",
			Message:            msg,
			Detail:             detail,
			Buttons:            []string{"取消", btnConfirm},
			CancelButton:       0,
			DestructiveButtons: []int{1},
		})
		if err != nil || res.Button != 1 {
			return
		}

		removedTargets := 0
		affectedRules := 0
		if rCount > 0 {
			curRules, _ := u.Store.ListRules()
			for _, r := range curRules {
				var kept []model.SyncTarget
				ruleChanged := false
				for _, tgt := range r.Targets {
					if matchCustomPreset(tgt.Label, tgt.TargetPath, []model.CustomCloudPreset{p}) != nil {
						ruleChanged = true
						removedTargets++
						continue
					}
					kept = append(kept, tgt)
				}
				if ruleChanged {
					r.Targets = kept
					if len(kept) == 0 {
						r.Enabled = false
					}
					if _, err := u.Store.UpsertRule(r); err == nil {
						affectedRules++
					}
				}
			}
			_ = u.Sched.ReloadWatchers()
		}

		cfg, _ := u.Store.GetSettings()
		next := make([]model.CustomCloudPreset, 0, len(cfg.CustomClouds))
		for _, item := range cfg.CustomClouds {
			if item.ID != p.ID {
				next = append(next, item)
			}
		}
		cfg.CustomClouds = next
		if err := u.Store.SaveSettings(cfg); err != nil {
			u.setNotice("移除预设网盘失败: "+err.Error(), true)
			return
		}

		if affectedRules > 0 {
			u.logSystem(model.LogWarn, "移除预设网盘「%s」，已同步删除 %d 条规则中的 %d 个关联目标", p.Name, affectedRules, removedTargets)
			u.setNotice(fmt.Sprintf("已移除预设「%s」及 %d 个关联目标", p.Name, removedTargets), false)
		} else {
			u.logSystem(model.LogInfo, "移除预设网盘「%s」", p.Name)
			u.setNotice("已移除预设网盘: "+p.Name, false)
		}
		u.Reload()
	}()
}

func (u *AppUI) saveSettings() {
	interval, err := strconv.Atoi(u.setIntervalStr)
	if err != nil || interval < 5 {
		u.setNotice("定时扫描间隔必须是大于等于 5 的整数（秒）", true)
		return
	}
	cbCount, err := strconv.Atoi(u.setCBCountStr)
	if err != nil || cbCount < 1 {
		u.setNotice("熔断删除数量阈值必须是大于等于 1 的整数", true)
		return
	}
	cbRatio, err := strconv.ParseFloat(u.setCBRatioStr, 64)
	if err != nil || cbRatio < 0.05 || cbRatio > 1.0 {
		u.setNotice("熔断删除占比阈值必须在 0.05 到 1.00 之间", true)
		return
	}
	idleMin, err := strconv.Atoi(strings.TrimSpace(u.setIdlePauseMinStr))
	if err != nil || idleMin < 1 || idleMin > 240 {
		u.setNotice("空闲暂停阈值必须是 1 到 240 之间的整数（分钟）", true)
		return
	}
	startAtLogin := u.setStartAtLogin
	pauseOnSleepOrIdle := u.setPauseOnSleepOrIdle

	go func() {
		cfg, _ := u.Store.GetSettings()
		cfg.ScanIntervalSec = interval
		cfg.CircuitBreakerCount = cbCount
		cfg.CircuitBreakerRatio = cbRatio
		cfg.StartAtLogin = startAtLogin
		cfg.PauseOnSleepOrIdle = pauseOnSleepOrIdle
		cfg.IdlePauseMinutes = idleMin

		loginWarn := ""
		if err := mygo.App.SetOpenAtLogin(startAtLogin); err != nil {
			loginWarn = "（开机自启需在安装后的正式应用中生效）"
		}
		if err := u.Store.SaveSettings(cfg); err != nil {
			u.setNotice("保存设置失败: "+err.Error(), true)
			return
		}
		u.Sched.UpdateInterval(interval)
		if u.OnPowerSettingChanged != nil {
			u.OnPowerSettingChanged()
		}
		u.logSystem(model.LogInfo, "更新常规设置（轮询 %ds，熔断 %d 个 / %.0f%%，休眠/空闲暂停 %v/%d 分钟，开机自启 %v）", interval, cbCount, cbRatio*100, pauseOnSleepOrIdle, idleMin, startAtLogin)
		u.setNotice("设置已保存"+loginWarn, false)
		u.Reload()
	}()
}
