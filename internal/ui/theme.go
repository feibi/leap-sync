package ui

import (
	"fmt"
	"math"
	"time"

	"leap-sync/internal/model"

	"github.com/egoist/mygo/ui"
)

// Unified Leap Sync Design Tokens
// Visual north star: a calm white desktop canvas with cool gray surfaces,
// graphite accents, flat controls, and clear opacity-driven type hierarchy.
var (
	// Layered cool-slate neutral surfaces
	colSidebarBg    = ui.Hex("#ECEFF4")
	colSidebarSep   = ui.Hex("#DDE2EA")
	colCanvasBg     = ui.Hex("#FFFFFF")
	colCardBg       = ui.Hex("#FFFFFF")
	colInsetBg      = ui.Hex("#F5F7FA")
	colRowHover     = ui.Hex("#F2F4F8")
	colChipHover    = ui.Hex("#E1E6EE")
	colCardBorder   = ui.Hex("#E3E7EE")
	colBorderStrong = ui.Hex("#CFD6E1")
	colDivider      = ui.Hex("#ECEFF4")
	colTrack        = ui.Hex("#DDE2EA")
	colPopShadow    = ui.RGBA(15, 23, 42, 0.10)

	// Graphite brand accent
	colBrand       = ui.Hex("#16191D")
	colBrandHover  = ui.Hex("#30353B")
	colBrandPress  = ui.Hex("#080A0C")
	colBrandSoft   = ui.Hex("#F2F4F7")
	colBrandSoftHv = ui.Hex("#E8EBEF")
	colBrandBorder = ui.Hex("#D4D9E2")
	colBrandFg     = ui.Hex("#FFFFFF")

	// Subtle neutral secondary accent
	colCyan       = ui.Hex("#525860")
	colCyanSoft   = ui.Hex("#EEF1F5")
	colCyanBorder = ui.Hex("#D9DEE5")
	colCyanFg     = ui.Hex("#30353B")

	// Soft hero surface
	colHeroBg     = ui.Hex("#F5F7FA")
	colHeroBorder = ui.Hex("#E5E8ED")

	// Alpha-based ink hierarchy for crisp primary vs subtitle separation
	colInk    = ui.Hex("#16191D")               // 100% — headings, primary titles, key metrics
	colMuted  = ui.RGBA(22, 25, 29, 0.68)       // 68%  — body copy, active secondary labels
	colSubtle = ui.RGBA(22, 25, 29, 0.50)       // 50%  — subtitles, descriptions, meta captions
	colUnit   = ui.RGBA(22, 25, 29, 0.38)       // 38%  — timestamps, units, placeholders

	// Toast surface (transient feedback only)
	colToastBg     = ui.Hex("#17202E")
	colToastBorder = ui.Hex("#263347")
	colToastErrBg  = ui.Hex("#7A1F1F")
	colToastErrBd  = ui.Hex("#A32C2C")
	colToastErrIco = ui.Hex("#FCA5A5")
	colToastOkIco  = ui.Hex("#E5E8ED")

	// Semantic status colors (harmonized saturation & soft tints)
	colSuccessBg  = ui.Hex("#EAF4EE")
	colSuccessFg  = ui.Hex("#286344")
	colSuccessDot = ui.Hex("#347C53")

	colSyncingBg  = ui.Hex("#E8EBEF")
	colSyncingFg  = ui.Hex("#30353B")
	colSyncingDot = ui.Hex("#16191D")

	colWarnBg      = ui.Hex("#FBF1DF")
	colWarnSoftBg  = ui.Hex("#FFFAF0")
	colWarnHoverBg = ui.Hex("#F6E7C9")
	colWarnBorder  = ui.Hex("#E9D5AF")
	colWarnFg      = ui.Hex("#895713")
	colWarnSubFg   = ui.RGBA(117, 73, 15, 0.78)
	colWarnDot     = ui.Hex("#AA701D")

	colErrBg     = ui.Hex("#FBECEB")
	colErrBorder = ui.Hex("#EDC9C6")
	colErrFg     = ui.Hex("#A3352D")
	colErrDot    = ui.Hex("#BC453B")

	colIdleBg  = ui.Hex("#EEF1F5")
	colIdleFg  = ui.RGBA(22, 25, 29, 0.54)
	colIdleDot = ui.Hex("#94A0B0")
)

// Unified 3+1 corner radius scale
const (
	radiusCard float32 = 14  // Main cards & panels
	radiusCtrl float32 = 10  // Groups, nav items, popovers
	radiusBtn  float32 = 8   // Buttons, inputs, icon badges, tags, chips
	radiusPill float32 = 999 // Status pills, dots, count badges
)

// Harmonized icon scale (strictly consistent across the entire app)
const (
	iconSizeSm      float32 = 14 // Buttons, inline chips, row actions, timestamps
	iconSizeMd      float32 = 16 // Sidebar nav, headers, KPI icons, list indicators
	iconSizeCloud   float32 = 16 // Inline cloud drive icons
	iconSizeCloudLg float32 = 20 // Preset management rows & previews
	badgeSm         float32 = 28 // Small icon badge (always houses 14px icon)
	badgeMd         float32 = 32 // Standard icon badge (always houses 16px icon)
)

// Unified spacing & sizing rhythm
const (
	spacePage   float32 = 24
	spaceCard   float32 = 20
	spaceGap    float32 = 16
	spaceRow    float32 = 12
	controlH    float32 = 34
	controlSm   float32 = 28
	sidebarW    float32 = 228
	topbarH     float32 = 54
	typePage    float32 = 20
	typeSection float32 = 15
)

// navPillMatch identifies the shared-element sliding highlight across sidebar items.
type navPillMatch struct{}

var (
	animQuickSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.04}}

	navPillTransition = ui.ElementTransition{
		Animation: &animQuickSpring,
		Match:     navPillMatch{},
		Position:  true,
		Size:      true,
	}

	pageTransition = ui.ElementTransition{
		Duration: 140 * time.Millisecond,
		Ease:     ui.EaseOut,
		Enter:    &ui.Motion{Y: 6, Opacity: 0},
		Position: true,
	}

	fastPanelTransition = ui.ElementTransition{
		Duration: 120 * time.Millisecond,
		Ease:     ui.EaseOut,
		Position: true,
	}

	toastTransition = ui.ElementTransition{
		Duration:     160 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 120 * time.Millisecond,
		Enter:        &ui.Motion{Y: 12, Opacity: 0},
		Exit:         &ui.Motion{Y: 8, Opacity: 0},
	}
)

func leapTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Dark = false
	t.Background = colCanvasBg
	t.Surface = colCardBg
	t.SurfaceHover = colRowHover
	t.SurfacePressed = colChipHover
	t.Border = colCardBorder
	t.Text = colInk
	t.TextMuted = colMuted
	t.Accent = colBrand
	t.AccentHover = colBrandHover
	t.AccentPressed = colBrandPress
	t.AccentText = colBrandFg
	t.InactiveAccent = colBrand
	t.Danger = colErrFg
	t.Warning = colWarnFg
	t.Success = colSuccessFg
	t.Selection = ui.RGBA(22, 25, 29, 0.14)
	t.Focus = ui.RGBA(22, 25, 29, 0.34)
	t.FocusRingWidth = 1.5
	t.FocusRingOffset = 1
	t.Scrollbar = ui.RGBA(20, 27, 38, 0.22)
	t.ScrollbarWidth = 6
	t.Radius = radiusBtn
	t.Spacing = 4
	t.FontSize = 13
	t.Font = ""
	return t
}

// surfaceCard is the single outer container tier — never nest another bordered card inside it.
func surfaceCard(c *ui.Context) ui.Element {
	return ui.Column(c).
		Background(colCardBg).
		Radius(radiusCard).
		Border(1, colCardBorder)
}

// editCard is a top-level inline create/edit panel with a crisp graphite outline.
func editCard(c *ui.Context, key string) ui.Element {
	return ui.Column(c).
		Key(key).
		Background(colCardBg).
		Radius(radiusCard).
		Border(1, colBrandBorder)
}

// groupedList renders hairline-divided rows directly inside a parent card without double borders.
func groupedList(c *ui.Context) ui.Element {
	return ui.Column(c).FillWidth()
}

// iconBadge renders a rounded square icon chip locked to the harmonized 28/32 scale.
func iconBadge(c *ui.Context, ico *ui.SVG, bg, fg ui.Color, size float32) ui.Element {
	icoSz := iconSizeMd
	if size <= badgeSm {
		size = badgeSm
		icoSz = iconSizeSm
	} else {
		size = badgeMd
	}
	return ui.Box(c).Size(size, size).Shrink(0).Radius(radiusBtn).Background(bg).Center().Children(func() {
		ui.Icon(c, ico).Size(icoSz, icoSz).TextColor(fg)
	})
}

// statusPill renders a soft-tinted pill strictly for live status indicators.
func statusPill(c *ui.Context, key, label string, bg, fg, dot ui.Color, pulse bool) {
	ui.Row(c).Key(key).Padding(4, 9).Gap(5).Radius(radiusPill).Background(bg).AlignItems(ui.Center).Shrink(0).Children(func() {
		d := ui.Box(c).Size(6, 6).Radius(radiusPill).Background(dot).Shrink(0)
		if pulse {
			alpha := float32(0.40 + 0.60*d.Loop("pulse-"+key, 1200*time.Millisecond, ui.Bounce(ui.EaseInOut)))
			d.Opacity(alpha)
		}
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
	})
}

// metaTag renders a crisp non-interactive metadata chip (type, target count, category).
func metaTag(c *ui.Context, label string, bg, fg ui.Color) {
	ui.Box(c).Padding(2, 8).Radius(radiusBtn).Background(bg).Center().Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).FontFeatures("tnum").SingleLine()
	})
}

// breathingDot renders a standalone status circle with optional breathing pulse animation.
func breathingDot(c *ui.Context, key string, size float32, color ui.Color, pulse bool) {
	d := ui.Box(c).Size(size, size).Radius(radiusPill).Background(color).Shrink(0)
	if pulse {
		alpha := float32(0.42 + 0.58*d.Loop("dot-"+key, 1400*time.Millisecond, ui.Bounce(ui.EaseInOut)))
		d.Opacity(alpha)
	}
}

// twoToneMetric displays a bold tabular primary value alongside a muted unit.
func twoToneMetric(c *ui.Context, mainVal, unitVal string, mainSize, unitSize float32, mainColor, unitColor ui.Color) {
	ui.RichText(c,
		ui.Span{
			Text:     mainVal,
			Size:     mainSize,
			Weight:   700,
			Color:    mainColor,
			Features: "tnum",
		},
		ui.Span{
			Text:     unitVal,
			Size:     unitSize,
			Weight:   400,
			Color:    unitColor,
			Features: "tnum",
		},
	).SingleLine()
}

// pillSegmented renders a flat shadow-free segmented control.
func pillSegmented(c *ui.Context, key string, selected *int, labels ...string) bool {
	changed := false
	ui.Row(c).Key(key).Height(controlSm + 4).Padding(3).Gap(2).Radius(radiusCtrl).Background(colInsetBg).AlignItems(ui.Center).Shrink(0).Children(func() {
		for i, lbl := range labels {
			idx := i
			active := *selected == idx
			btn := ui.ButtonBase(c.Key(fmt.Sprintf("%s-%d", key, idx))).
				FillHeight().
				Padding(0, 11).
				Radius(radiusBtn).
				Cursor(ui.CursorPointer)
			if active {
				btn.Background(colCardBg).Border(1, colCardBorder)
			} else if btn.Hovered() {
				btn.Background(colChipHover)
			}
			btn.Children(func() {
				txtColor := colSubtle
				weight := 500
				if active {
					txtColor = colInk
					weight = 600
				}
				ui.Text(c, lbl).FontSize(12).FontWeight(weight).TextColor(txtColor).SingleLine()
			})
			if btn.Clicked() && *selected != idx {
				*selected = idx
				changed = true
			}
		}
	})
	return changed
}

// primaryBtn renders the unified graphite primary CTA button.
func primaryBtn(c *ui.Context, key, label string, ico *ui.SVG, disabled bool) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).
		Height(controlH).
		Padding(0, 15).
		Gap(6).
		Radius(radiusBtn).
		Background(colBrand).
		Cursor(ui.CursorPointer).
		Disabled(disabled)
	fg := colBrandFg
	if disabled {
		btn.Background(colIdleBg)
		fg = colIdleFg
	} else if btn.Hovered() {
		btn.Background(colBrandHover)
	}
	btn.Children(func() {
		if ico != nil {
			ui.Icon(c, ico).Size(iconSizeSm, iconSizeSm).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
	})
	return btn
}

// secondaryBtn renders the unified secondary bordered button.
func secondaryBtn(c *ui.Context, key, label string, ico *ui.SVG, disabled bool) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).
		Height(controlH).
		Padding(0, 13).
		Gap(6).
		Radius(radiusBtn).
		Background(colCardBg).
		Border(1, colCardBorder).
		Cursor(ui.CursorPointer).
		Disabled(disabled)
	fg := colInk
	if disabled {
		btn.Background(colIdleBg)
		fg = colIdleFg
	} else if btn.Hovered() {
		btn.Background(colRowHover).Border(1, colBorderStrong)
	}
	btn.Children(func() {
		if ico != nil {
			ui.Icon(c, ico).Size(iconSizeSm, iconSizeSm).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
	})
	return btn
}

// smallBtn renders a compact 28px secondary button for table rows and inline toolbars.
func smallBtn(c *ui.Context, key, label string, ico *ui.SVG, disabled bool) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).
		Height(controlSm).
		Padding(0, 10).
		Gap(5).
		Radius(radiusBtn).
		Background(colCardBg).
		Border(1, colCardBorder).
		Cursor(ui.CursorPointer).
		Disabled(disabled).
		Shrink(0)
	fg := colInk
	if disabled {
		btn.Background(colIdleBg)
		fg = colIdleFg
	} else if btn.Hovered() {
		btn.Background(colRowHover).Border(1, colBorderStrong)
	}
	btn.Children(func() {
		if ico != nil {
			ui.Icon(c, ico).Size(iconSizeSm, iconSizeSm).TextColor(fg)
		}
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
	})
	return btn
}

// ghostBtn renders a quiet borderless row action button.
func ghostBtn(c *ui.Context, key, label string, ico *ui.SVG, fg ui.Color, hoverBg ui.Color) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).
		Height(controlSm).
		Padding(0, 9).
		Gap(5).
		Radius(radiusBtn).
		Cursor(ui.CursorPointer).
		Shrink(0)
	if btn.Hovered() {
		btn.Background(hoverBg)
	}
	btn.Children(func() {
		if ico != nil {
			ui.Icon(c, ico).Size(iconSizeSm, iconSizeSm).TextColor(fg)
		}
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
	})
	return btn
}

// textLinkBtn renders a subtle inline navigation link button.
func textLinkBtn(c *ui.Context, key, label string) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).
		Padding(4, 8).
		Radius(radiusBtn).
		Cursor(ui.CursorPointer).
		Shrink(0)
	if btn.Hovered() {
		btn.Background(colBrandSoft)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(colMuted).SingleLine()
	})
	return btn
}

// activityLineChart draws a smooth cubic-bezier activity line chart with soft area fill,
// horizontal hairline gridlines, and white-haloed data dots.
func activityLineChart(c *ui.Context, key string, bars []activityBar, isEmpty bool, height float32) {
	if len(bars) == 0 {
		return
	}
	box := ui.Box(c).Key(key).FillWidth().Height(height)
	ratios := make([]float32, len(bars))
	for i, b := range bars {
		r := b.ratio
		if isEmpty || b.isEmpty {
			r = 0
		}
		if r < 0 {
			r = 0
		}
		if r > 1 {
			r = 1
		}
		ratios[i] = box.AnimateTo(fmt.Sprintf("line-pt-%s-%d", key, i), r, animQuickSpring)
	}

	box.Draw(func(p *ui.Painter, r ui.Rect) {
		padX := float32(14)
		padTop := float32(10)
		padBot := float32(8)
		plotW := r.W - padX*2
		plotH := r.H - padTop - padBot
		if plotW < 16 || plotH < 16 {
			return
		}
		baseY := r.Y + padTop + plotH

		// Subtle horizontal hairline gridlines (top, mid, baseline)
		gridCol := colDivider
		for i := 0; i <= 2; i++ {
			gy := r.Y + padTop + plotH*float32(i)/2
			p.Line(r.X, gy, r.X+r.W, gy, 1, gridCol)
		}

		// Compute point positions evenly across plot width
		type pt struct{ x, y float32 }
		pts := make([]pt, len(ratios))
		if len(ratios) == 1 {
			pts[0] = pt{x: r.X + padX + plotW/2, y: baseY - plotH*ratios[0]}
		} else {
			step := plotW / float32(len(ratios)-1)
			for i, val := range ratios {
				pts[i] = pt{x: r.X + padX + step*float32(i), y: baseY - plotH*val}
			}
		}

		if len(pts) >= 2 {
			line := (&ui.Path{}).Cap(ui.RoundCap).Join(ui.RoundJoin)
			area := &ui.Path{}
			line.MoveTo(pts[0].x, pts[0].y)
			area.MoveTo(pts[0].x, baseY)
			area.LineTo(pts[0].x, pts[0].y)
			for i := 0; i < len(pts)-1; i++ {
				p0, p1 := pts[i], pts[i+1]
				cx := (p0.x + p1.x) / 2
				line.CubeTo(cx, p0.y, cx, p1.y, p1.x, p1.y)
				area.CubeTo(cx, p0.y, cx, p1.y, p1.x, p1.y)
			}
			area.LineTo(pts[len(pts)-1].x, baseY)
			area.Close()

			if !isEmpty {
				p.FillPathGradient(area, ui.LinearGradient{
					From:  ui.RGBA(22, 25, 29, 0.11),
					To:    ui.RGBA(22, 25, 29, 0.00),
					Angle: 180,
				})
				p.StrokePath(line, 2, colBrand)
			} else {
				p.StrokePath(line, 1.5, colBorderStrong)
			}
		}

		// Crisp white-haloed data dots
		for i, pt := range pts {
			dotColor := colBrand
			rad := float32(3.5)
			if isEmpty || bars[i].isEmpty {
				dotColor = colBorderStrong
				rad = 2.5
			} else if bars[i].active {
				rad = 4.5
			}
			p.FillPath((&ui.Path{}).Circle(pt.x, pt.y, rad+2), colCardBg)
			p.FillPath((&ui.Path{}).Circle(pt.x, pt.y, rad), dotColor)
		}
	})
}

func targetPillStyle(tgt model.SyncTarget) (label string, bg, fg, dot ui.Color, pulse bool) {
	if !tgt.Enabled {
		return "已停用", colIdleBg, colIdleFg, colIdleDot, false
	}
	switch tgt.Status {
	case model.StatusSyncing:
		return "同步中", colSyncingBg, colSyncingFg, colSyncingDot, true
	case model.StatusOffline:
		return "离线跳过", colWarnBg, colWarnFg, colWarnDot, false
	case model.StatusCircuitBreaker:
		return "熔断告警", colWarnBg, colWarnFg, colWarnDot, false
	case model.StatusError:
		return "错误", colErrBg, colErrFg, colErrDot, false
	default:
		return "已同步", colSuccessBg, colSuccessFg, colSuccessDot, false
	}
}

// Keep math referenced only if needed later.
var _ = math.Min
