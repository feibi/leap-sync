package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"leap-sync/internal/model"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (u *AppUI) viewMigration(c *ui.Context) {
	rules, _, _, settings, _, _, _ := u.snapshot()
	presets := settings.CustomClouds
	detected := detectedCloudCount(u.Roots)
	winW, _ := c.Size()
	compact := winW < 1000

	// Full-width Scroll keeps scrollbar flush against the rightmost window edge.
	ui.Scroll(c.Key("migration-scroll")).Grow(1).Fill().Children(func() {
		ui.Column(c).Gap(spaceGap).Padding(spaceGap, spacePage, spacePage, spacePage).FillWidth().Children(func() {
			// Summary strip highlighting portable snapshot contents
			ui.Row(c).
				Padding(18, spaceCard).
				Gap(spaceGap).
				Radius(radiusCard).
				Background(colHeroBg).
				Border(1, colHeroBorder).
				AlignItems(ui.Center).
				Children(func() {
					iconBadge(c, icoMigration, colCardBg, colBrand, badgeMd)
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, "跨设备便携配置迁移").FontSize(typeSection).Bold().TextColor(colInk).SingleLine()
						ui.Text(c, "导出时自动将本机路径折叠为 {{VAR}} 变量，换机导入自动映射为新设备的真实主目录与云盘路径。").FontSize(12).TextColor(colSubtle)
					})
					ui.Row(c).Gap(20).Shrink(0).AlignItems(ui.Center).Children(func() {
						migStat(c, fmt.Sprintf("%d", len(rules)), "条规则")
						migStat(c, fmt.Sprintf("%d", len(presets)), "个预设")
						migStat(c, fmt.Sprintf("%d/3", detected), "云盘就绪")
					})
				})

			// Dual Export / Import action cards
			exportCard := func() {
				surfaceCard(c).Key("mig-export-card").Grow(1).Basis(0).MinWidth(0).Padding(spaceCard).Gap(12).Transition(fastPanelTransition).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						iconBadge(c, icoExport, colBrandSoft, colBrand, badgeMd)
						ui.Column(c).Gap(1).Children(func() {
							ui.Text(c, "导出便携配置").FontSize(typeSection).Bold().TextColor(colInk)
							ui.Text(c, "生成跨平台 JSON 备份文件").FontSize(12).TextColor(colSubtle)
						})
					})
					ui.Text(c, "包含全部同步规则、预设网盘与安全参数（不含本地快照与日志），可安全同步或分享至另一台设备。").FontSize(13).TextColor(colMuted).LineHeight(1.55)
					ui.Spacer(c)
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						if primaryBtn(c, "export-cfg", "导出配置 JSON", icoExport, false).Clicked() {
							go u.exportConfig()
						}
					})
				})
			}

			importCard := func() {
				surfaceCard(c).Key("mig-import-card").Grow(1).Basis(0).MinWidth(0).Padding(spaceCard).Gap(12).Transition(fastPanelTransition).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						iconBadge(c, icoImport, colCyanSoft, colCyanFg, badgeMd)
						ui.Column(c).Gap(1).Children(func() {
							ui.Text(c, "导入便携配置").FontSize(typeSection).Bold().TextColor(colInk)
							ui.Text(c, "还原规则并自动匹配本机云盘路径").FontSize(12).TextColor(colSubtle)
						})
					})
					ui.Text(c, "从已有 JSON 文件恢复规则、预设与参数，并自动把路径变量展开为当前设备的真实目录后立即启动监听与同步。").FontSize(13).TextColor(colMuted).LineHeight(1.55)
					ui.Spacer(c)
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						if secondaryBtn(c, "import-cfg", "选择 JSON 并导入", icoImport, false).Clicked() {
							go u.importConfig()
						}
					})
				})
			}

			if compact {
				ui.Column(c).Key("mig-io-col").Gap(spaceGap).FillWidth().Transition(fastPanelTransition).Children(func() {
					exportCard()
					importCard()
				})
			} else {
				ui.Row(c).Key("mig-io-row").Gap(spaceGap).FillWidth().AlignItems(ui.Stretch).Transition(fastPanelTransition).Children(func() {
					exportCard()
					importCard()
				})
			}

			// Detected cloud root variables table (flat hairline rows)
			surfaceCard(c).Padding(spaceCard).Gap(spaceRow).Transition(fastPanelTransition).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					iconBadge(c, icoCloud, colInsetBg, colInk, badgeMd)
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "已探测到的路径变量").FontSize(typeSection).Bold().TextColor(colInk)
						ui.Text(c, "按最长路径优先折叠，确保嵌套在主目录下的云盘目录不会误折叠为 {{HOME}}").FontSize(12).TextColor(colSubtle)
					})
				})

				ui.Box(c).FillWidth().Height(1).Background(colDivider)
				groupedList(c).Children(func() {
					u.rootCardRow(c, "{{HOME}}", u.Roots.Home, "", false)
					u.rootCardRow(c, "{{ONEDRIVE}}", u.Roots.OneDrive, CloudOneDrive, true)
					u.rootCardRow(c, "{{GDRIVE}}", u.Roots.GDrive, CloudGDrive, true)
					u.rootCardRow(c, "{{ICLOUD}}", u.Roots.ICloud, CloudICloud, true)
				})
			})

			// Concise 3-step guide with vertical hairlines (no nested inner boxes)
			surfaceCard(c).Padding(spaceCard).Gap(spaceRow).Children(func() {
				ui.Text(c, "换机迁移步骤").FontSize(typeSection).Bold().TextColor(colInk)
				ui.Box(c).FillWidth().Height(1).Background(colDivider)
				ui.Row(c).Gap(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
					migStep(c, "1", "在旧设备导出", "点击「导出配置 JSON」保存到任意网盘或 U 盘。", false)
					migStep(c, "2", "在新设备登录网盘", "先确认 OneDrive、Google Drive 或 iCloud 已完成挂载。", true)
					migStep(c, "3", "导入并对齐快照", "导入 JSON 后应用会自动还原路径并零拷贝对齐同名同内容文件。", true)
				})
			})
		})
	})
}

func migStat(c *ui.Context, val, label string) {
	ui.Column(c).Gap(1).AlignItems(ui.End).Children(func() {
		ui.Text(c, val).FontSize(18).Bold().TextColor(colInk).FontFeatures("tnum").SingleLine()
		ui.Text(c, label).FontSize(11).TextColor(colMuted).SingleLine()
	})
}

func migStep(c *ui.Context, num, title, desc string, divider bool) {
	col := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(4, 16, 4, 16).Gap(6)
	if !divider {
		col.Padding(4, 16, 4, 0)
	} else {
		col.BorderWidth(0, 0, 0, 1).BorderColor(colDivider)
	}
	col.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(20, 20).Radius(radiusPill).Background(colInsetBg).Center().Shrink(0).Children(func() {
				ui.Text(c, num).FontSize(11).Bold().TextColor(colInk).FontFeatures("tnum")
			})
			ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(colInk).SingleLine()
		})
		ui.Text(c, desc).FontSize(12).TextColor(colSubtle).LineHeight(1.5)
	})
}

func (u *AppUI) rootCardRow(c *ui.Context, token, val string, kind CloudKind, divider bool) {
	if divider {
		ui.Box(c).FillWidth().Height(1).Background(colDivider)
	}
	detected := val != ""
	display := val
	if !detected {
		display = "未检测到该目录"
	}
	dot := colIdleDot
	if detected {
		dot = colSuccessDot
	}
	row := ui.Row(c).Key("root-"+token).Padding(10, 6).Gap(12).Radius(radiusBtn).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(colRowHover)
	}
	row.Children(func() {
		if kind == "" {
			ui.Box(c).Size(iconSizeCloud, iconSizeCloud).Center().Shrink(0).Children(func() {
				ui.Icon(c, icoHome).Size(iconSizeMd, iconSizeMd).TextColor(colMuted)
			})
		} else {
			img := renderCloudIcon(c, kind, iconSizeCloud)
			if !detected {
				img.Opacity(0.38)
			}
		}
		ui.Box(c).Width(108).Shrink(0).Padding(3, 8).Radius(radiusBtn).Background(colInsetBg).Center().Children(func() {
			ui.Text(c, token).FontSize(12).FontWeight(600).TextColor(colInk).SingleLine()
		})
		txtColor := colInk
		if !detected {
			txtColor = colUnit
		}
		ui.Text(c, display).Grow(1).MinWidth(0).FontSize(12).TextColor(txtColor).SingleLine().Ellipsis("…")
		if detected {
			if ghostBtn(c, "copy-root-"+token, "复制", icoCopy, colMuted, colInsetBg).Clicked() {
				c.WriteClipboard(val)
				u.setNotice("已复制路径: "+val, false)
			}
		}
		ui.Row(c).Width(56).Gap(5).Justify(ui.End).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Box(c).Size(6, 6).Radius(radiusPill).Background(dot)
			status := "未探测"
			sColor := colUnit
			if detected {
				status = "就绪"
				sColor = colSuccessFg
			}
			ui.Text(c, status).FontSize(12).FontWeight(500).TextColor(sColor).SingleLine()
		})
	})
}

func (u *AppUI) exportConfig() {
	savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      u.Win,
		Title:       "导出便携配置 JSON",
		DefaultPath: "leap-sync-config.json",
		Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil || savePath == "" {
		return
	}
	pc, err := u.Store.ExportPortable(u.Roots)
	if err != nil {
		u.setNotice("导出失败: "+err.Error(), true)
		return
	}
	data, err := json.MarshalIndent(pc, "", "  ")
	if err != nil {
		u.setNotice("序列化失败: "+err.Error(), true)
		return
	}
	if err := os.WriteFile(savePath, data, 0o644); err != nil {
		u.setNotice("写入文件失败: "+err.Error(), true)
		return
	}
	u.logSystem(model.LogInfo, "导出便携配置至 %s（含 %d 条规则）", filepath.Base(savePath), len(pc.Rules))
	u.setNotice("已导出便携配置: "+savePath, false)
}

func (u *AppUI) importConfig() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  u.Win,
		Title:   "导入便携配置 JSON",
		Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil || len(paths) == 0 {
		return
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		u.setNotice("读取文件失败: "+err.Error(), true)
		return
	}
	var pc model.PortableConfig
	if err := json.Unmarshal(data, &pc); err != nil {
		u.setNotice("JSON 解析失败: "+err.Error(), true)
		return
	}
	if err := u.Store.ImportPortable(pc, u.Roots); err != nil {
		u.setNotice("导入失败: "+err.Error(), true)
		return
	}
	_ = u.Sched.ReloadWatchers()
	u.mu.Lock()
	u.settingsLoaded = false
	u.mu.Unlock()
	u.logSystem(model.LogInfo, "从 %s 导入便携配置（含 %d 条规则）", filepath.Base(paths[0]), len(pc.Rules))
	u.setNotice("便携配置已导入，正在同步启用规则", false)
	u.Reload()
	u.Sched.SyncAll()
}
