package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// View renders the Leap Sync desktop window using a two-column native shell.
// Outer page containers carry zero horizontal padding so content scrollbars hug
// the absolute rightmost edge of the window.
func (u *AppUI) View(c *ui.Context) {
	c.SetTheme(leapTheme())
	c.OnShortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
	if c.Shortcut(ui.Cmd, ui.KeyW) && u.Win != nil {
		u.Win.Hide()
	}

	bar := c.TitleBar()
	rules, conflicts, _, settings, paused, notice, noticeIsErr := u.snapshot()
	autoPaused, autoReason := u.autoPauseSnapshot()
	lastSync := latestSyncTime(rules)
	intervalSec := settings.ScanIntervalSec
	if intervalSec <= 0 {
		intervalSec = 30
	}

	sideTopPad := bar.Bottom + 10
	if sideTopPad < 18 {
		sideTopPad = 18
	}

	ui.Box(c).Fill().Background(colCanvasBg).Children(func() {
		ui.Row(c).Fill().Children(func() {
			// Full-height left sidebar on cool-mist slate
			ui.Column(c).
				Width(sidebarW).
				Shrink(0).
				FillHeight().
				Padding(0, 12, 14, 12).
				Gap(3).
				Background(colSidebarBg).
				BorderWidth(0, 1, 0, 0).
				BorderColor(colSidebarSep).
				Children(func() {
					// Draggable top safe zone clearing macOS traffic lights.
					sideDrag := ui.Box(c).FillWidth().Height(sideTopPad).Shrink(0).DragWindow()
					if sideDrag.WindowDoubleClicked() && u.Win != nil {
						u.Win.ToggleMaximize()
					}

					// Larger brand header: render embedded icon directly with zero extra backdrop/shadow
					ui.Row(c).Padding(4, 8, 20, 8).Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
						if bm := AppIconBitmap(); bm != nil {
							ui.Image(c, bm).Size(44, 44).Shrink(0)
						} else {
							ui.Box(c).Size(44, 44).Shrink(0).Radius(11).Background(colBrand).Center().Children(func() {
								ui.Icon(c, icoBrandSync).Size(22, 22).TextColor(colBrandFg)
							})
						}
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, "Leap Sync").FontSize(16).Bold().TextColor(colInk).SingleLine()
							ui.Text(c, "多网盘双向同步").FontSize(11).TextColor(colSubtle).SingleLine()
						})
					})

					// Navigation items: Migration has its own menu entry, Settings is last.
					u.navButton(c, "dashboard", "概览", icoDashboard, 0)
					u.navButton(c, "rules", "同步规则", icoRules, 0)
					u.navButton(c, "conflicts", "日志与冲突", icoAlert, len(conflicts))
					u.navButton(c, "migration", "迁移", icoMigration, 0)
					u.navButton(c, "settings", "设置", icoSettings, 0)

					ui.Spacer(c)

					// Soft recessed bottom daemon status card (blends calmly with #ECEFF4 sidebar)
					ui.Column(c).
						Padding(12, 12).
						Gap(7).
						Radius(radiusCtrl).
						Background(ui.RGBA(22, 25, 29, 0.045)).
						Children(func() {
							ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
								switch {
								case paused:
									breathingDot(c, "sidebar-paused", 7, colWarnDot, false)
									ui.Text(c, "同步已暂停").FontSize(12).FontWeight(600).TextColor(colWarnFg).SingleLine()
								case autoPaused:
									breathingDot(c, "sidebar-autopaused", 7, colCyan, false)
									lbl := "已自动暂停"
									if autoReason != "" {
										lbl = autoReason
									}
									ui.Text(c, lbl).FontSize(12).FontWeight(600).TextColor(colCyanFg).SingleLine().Ellipsis("…")
								default:
									breathingDot(c, "sidebar-running", 7, colSuccessDot, true)
									ui.Text(c, "守护运行中").FontSize(12).FontWeight(600).TextColor(colInk).SingleLine()
								}
							})

							syncHint := "等待同步"
							if lastSync != nil {
								syncHint = "上次 " + lastSync.Local().Format("15:04")
							}
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, syncHint).Grow(1).MinWidth(0).FontSize(11).TextColor(colSubtle).FontFeatures("tnum").SingleLine()
								ui.Row(c).
									Padding(2, 6).
									Gap(4).
									Radius(radiusBtn).
									Background(ui.RGBA(22, 25, 29, 0.06)).
									AlignItems(ui.Center).
									Shrink(0).
									Children(func() {
										ui.Icon(c, icoClock).Size(12, 12).TextColor(colSubtle)
										ui.Text(c, fmt.Sprintf("%ds", intervalSec)).FontSize(11).FontWeight(500).TextColor(colMuted).FontFeatures("tnum").SingleLine()
									})
							})
						})
				})

			// Right column: flush integrated topbar + full-width page workspace (edge scrollbar)
			ui.Column(c).Grow(1).Fill().Children(func() {
				u.renderTopTitleBar(c, bar)

				ui.Column(c).Key("page-" + u.tab).Grow(1).Fill().Transition(pageTransition).Children(func() {
					switch u.tab {
					case "rules":
						u.viewRules(c)
					case "conflicts":
						u.viewConflicts(c)
					case "migration":
						u.viewMigration(c)
					case "settings":
						u.viewSettings(c)
					default:
						u.viewDashboard(c)
					}
				})
			})
		})

		// Fixed floating toast overlay — never shifts or occupies page space.
		if notice != "" {
			u.renderFloatingToast(c, notice, noticeIsErr)
		}
	})
}

func (u *AppUI) renderFloatingToast(c *ui.Context, notice string, isErr bool) {
	bg := colToastBg
	border := colToastBorder
	ico := icoCheckCircle
	icoColor := colToastOkIco
	if isErr {
		bg = colToastErrBg
		border = colToastErrBd
		ico = icoAlert
		icoColor = colToastErrIco
	}
	ui.Row(c).
		Key("floating-toast").
		Absolute().
		Right(spacePage).
		Bottom(20).
		MaxWidth(440).
		Padding(11, 14).
		Gap(9).
		Radius(radiusCard).
		Background(bg).
		Border(1, border).
		Shadow(0, 8, 24, 0, ui.RGBA(15, 29, 48, 0.22)).
		AlignItems(ui.Center).
		ZIndex(100).
		Transition(toastTransition).
		Children(func() {
			ui.Icon(c, ico).Size(15, 15).TextColor(icoColor).Shrink(0)
			ui.Text(c, notice).FontSize(13).TextColor(colBrandFg)
			closeBtn := ui.ButtonBase(c.Key("dismiss-notice")).Padding(3).Radius(radiusPill).Cursor(ui.CursorPointer).Shrink(0)
			if closeBtn.Hovered() {
				closeBtn.Background(ui.RGBA(255, 255, 255, 0.14))
			}
			closeBtn.Children(func() {
				ui.Icon(c, icoClose).Size(13, 13).TextColor(ui.RGBA(255, 255, 255, 0.78))
			})
			if closeBtn.Clicked() {
				u.clearNotice()
			}
		})
}

// renderTopTitleBar renders a calm, uncluttered draggable title bar showing only
// the current section title (polling/refresh moved to sidebar; search lives on Rules).
func (u *AppUI) renderTopTitleBar(c *ui.Context, bar ui.TitleBar) {
	barH := bar.Height
	if barH < topbarH {
		barH = topbarH
	}
	rightPad := bar.Right + spacePage

	topBar := ui.Row(c).
		FillWidth().
		Height(barH).
		Shrink(0).
		Padding(0, rightPad, 0, spacePage).
		Gap(10).
		Background(colCanvasBg).
		BorderWidth(0, 0, 1, 0).
		BorderColor(colDivider).
		AlignItems(ui.Center).
		DragWindow()
	if topBar.WindowDoubleClicked() && u.Win != nil {
		u.Win.ToggleMaximize()
	}

	topBar.Children(func() {
		ui.Text(c, tabTitle(u.tab)).
			Key("topbar-h1-" + u.tab).
			FontSize(typePage).
			Bold().
			TextColor(colInk).
			SingleLine().
			Shrink(0).
			Transition(ui.ElementTransition{
				Duration: 150 * time.Millisecond,
				Ease:     ui.EaseOut,
				Enter:    &ui.Motion{Y: 5, Opacity: 0},
			})

		ui.Spacer(c)
	})
}

func (u *AppUI) navButton(c *ui.Context, id, label string, ico *ui.SVG, badgeCount int) {
	active := u.tab == id
	btn := ui.ButtonBase(c.Key("nav-"+id)).
		FillWidth().
		Height(36).
		Padding(0, 11).
		Radius(radiusCtrl).
		Cursor(ui.CursorPointer)
	if !active && btn.Hovered() {
		btn.Background(colChipHover)
	}
	btn.Children(func() {
		if active {
			ui.Box(c).
				Key("nav-active-pill").
				Absolute().
				Top(0).Right(0).Bottom(0).Left(0).
				Radius(radiusCtrl).
				Background(colBrand).
				ZIndex(0).
				Transition(navPillTransition)
		}
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).ZIndex(1).Children(func() {
			iconColor := colSubtle
			txtColor := colMuted
			weight := 400
			if active {
				iconColor = colBrandFg
				txtColor = colBrandFg
				weight = 500
			}
			ui.Icon(c, ico).Size(iconSizeMd, iconSizeMd).TextColor(iconColor).Shrink(0)
			ui.Text(c, label).Grow(1).FontSize(13).FontWeight(weight).TextColor(txtColor).SingleLine()
			if badgeCount > 0 {
				badgeBg := colWarnBg
				badgeFg := colWarnFg
				if active {
					badgeBg = ui.RGBA(255, 255, 255, 0.18)
					badgeFg = colBrandFg
				}
				ui.Box(c).Padding(2, 7).Radius(radiusPill).Background(badgeBg).Center().Shrink(0).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", badgeCount)).FontSize(11).FontWeight(700).TextColor(badgeFg).FontFeatures("tnum").SingleLine()
				})
			}
		})
	})
	if btn.Clicked() {
		u.switchTab(id)
	}
}
