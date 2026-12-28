package main

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"leap-sync/internal/engine"
	"leap-sync/internal/model"
	"leap-sync/internal/platform"
	"leap-sync/internal/scheduler"
	"leap-sync/internal/store"
	appUI "leap-sync/internal/ui"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	dbPath, err := store.DefaultDBPath()
	if err != nil {
		log.Fatalf("resolve db path: %v", err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("open db %s: %v", dbPath, err)
	}
	defer st.Close()

	roots := platform.DetectCloudRoots()
	syncer := &engine.Syncer{
		Store: st,
		Roots: roots,
	}
	sched, err := scheduler.New(st, syncer)
	if err != nil {
		log.Fatalf("init scheduler: %v", err)
	}
	defer sched.Stop()

	u := appUI.NewAppUI(st, syncer, sched, roots)
	syncer.OnChange = u.Reload

	mygo.App.SetName("Leap Sync")
	mygo.App.SetVersion("0.1.0")
	// Keep the app as a regular Dock app while the window is open; switch to
	// menu-bar-only accessory when auto-launched silently or hidden to the tray.
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)

	// Keep the background tray daemon alive when the window is closed or hidden.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		u.Quitting = true
		sched.Stop()
	})
	mygo.App.OnActivate(func(hasVisible bool) {
		if !hasVisible && u.Win != nil {
			if runtime.GOOS == "darwin" {
				mygo.App.Dock.Show()
				_ = mygo.App.Dock.SetIcon(appUI.AppIcon())
			}
			u.Win.Show()
			u.Win.Focus()
		}
	})

	mygo.App.WhenReady(func() {
		openedAtLogin := mygo.App.WasOpenedAtLogin()
		if err := mygo.App.Dock.SetIcon(appUI.AppIcon()); err != nil {
			log.Printf("warning: failed to set dock icon: %v", err)
		}
		if runtime.GOOS == "darwin" && openedAtLogin {
			mygo.App.Dock.Hide()
		}

		showMain := func() {
			if u.Win == nil {
				return
			}
			u.Reload()
			if runtime.GOOS == "darwin" {
				mygo.App.Dock.Show()
				_ = mygo.App.Dock.SetIcon(appUI.AppIcon())
			}
			u.Win.Show()
			u.Win.Focus()
		}

		win := mygo.NewWindow(mygo.WindowOptions{
			Title:         "Leap Sync",
			Width:         1160,
			Height:        740,
			MinWidth:      920,
			MinHeight:     620,
			TitleBarStyle: mygo.TitleBarHiddenInset,
			Hidden:        openedAtLogin,
			Content:       ui.View(u.View),
		})
		u.Win = win
		if err := win.SetIcon(appUI.AppIcon()); err != nil {
			log.Printf("warning: failed to set window icon: %v", err)
		}

		win.OnHide(func() {
			if runtime.GOOS == "darwin" && !u.Quitting {
				mygo.App.Dock.Hide()
			}
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if !u.Quitting {
				e.PreventDefault()
				win.Hide()
			}
		})

		pauseItem := &mygo.MenuItem{
			Label: "暂停自动同步",
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				next := !sched.IsPaused()
				_ = sched.SetPaused(next)
				if next {
					it.Label = "恢复自动同步"
				} else {
					it.Label = "暂停自动同步"
				}
				u.Reload()
			},
		}
		if sched.IsPaused() {
			pauseItem.Label = "恢复自动同步"
		}

		trayMenu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: "打开主界面", Click: func(*mygo.MenuItem, *mygo.Window) { showMain() }},
			{Label: "立即全部同步", Click: func(*mygo.MenuItem, *mygo.Window) { sched.SyncAll() }},
			pauseItem,
			mygo.Separator(),
			{Label: "退出 Leap Sync", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		})

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "leap-sync-tray",
			Icon:           appUI.TrayIcon(),
			IconIsTemplate: runtime.GOOS == "darwin",
			ToolTip:        "Leap Sync — 多网盘双向同步",
		})
		if err != nil {
			log.Printf("warning: failed to create tray icon: %v", err)
		} else {
			u.Tray = tray
			if runtime.GOOS == "linux" {
				tray.SetMenu(trayMenu)
			} else {
				tray.OnClick(showMain)
				tray.OnRightClick(func() {
					tray.SetMenu(trayMenu)
					defer tray.SetMenu(nil)
					tray.PopUpMenu()
				})
			}
			mygo.App.OnWillQuit(func(*mygo.QuitEvent) { tray.Destroy() })
		}

		sched.Start()
		if !sched.IsPaused() {
			sched.SyncAll()
		}

		// Monitor system sleep, screen lock, and user idle time for optional auto-pause.
		startPowerIdleMonitor(st, sched, u)
	})

	if err := mygo.App.Run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func startPowerIdleMonitor(st *store.Store, sched *scheduler.Scheduler, u *appUI.AppUI) {
	var (
		mu          sync.Mutex
		sleepPaused bool
		lockPaused  bool
		idlePaused  bool
		idleMinutes int
		stopCh      = make(chan struct{})
		stopOnce    sync.Once
	)

	applyState := func(reason string) {
		cfg, err := st.GetSettings()
		if err != nil || !cfg.PauseOnSleepOrIdle {
			if sched.SetAutoPaused(false, "") {
				_ = st.AppendLog("", "", model.LogInfo, "[系统] 已关闭休眠/空闲暂停，恢复自动同步")
				if !sched.IsPaused() {
					sched.SyncAll()
				}
			}
			return
		}
		mu.Lock()
		sp, lp, ip, im := sleepPaused, lockPaused, idlePaused, idleMinutes
		mu.Unlock()

		var nextPaused bool
		var nextReason string
		switch {
		case sp:
			nextPaused, nextReason = true, "系统休眠"
		case lp:
			nextPaused, nextReason = true, "屏幕已锁定"
		case ip:
			nextPaused, nextReason = true, fmt.Sprintf("空闲已达 %d 分钟", im)
		}

		wasAuto, _ := sched.IsAutoPaused()
		changed := sched.SetAutoPaused(nextPaused, nextReason)
		if !changed {
			return
		}
		if nextPaused {
			_ = st.AppendLog("", "", model.LogInfo, fmt.Sprintf("[系统] 检测到%s，已自动暂停同步", nextReason))
		} else if wasAuto {
			if reason != "" {
				_ = st.AppendLog("", "", model.LogInfo, fmt.Sprintf("[系统] %s，已恢复自动同步", reason))
			} else {
				_ = st.AppendLog("", "", model.LogInfo, "[系统] 已恢复自动同步")
			}
			if !sched.IsPaused() {
				sched.SyncAll()
			}
		}
		u.Reload()
	}

	offSuspend := mygo.Power.OnSuspend(func() {
		mu.Lock()
		sleepPaused = true
		mu.Unlock()
		applyState("系统即将休眠")
	})
	offResume := mygo.Power.OnResume(func() {
		mu.Lock()
		sleepPaused = false
		mu.Unlock()
		applyState("系统已唤醒")
	})
	offLock := mygo.Power.OnLockScreen(func() {
		mu.Lock()
		lockPaused = true
		mu.Unlock()
		applyState("屏幕已锁定")
	})
	offUnlock := mygo.Power.OnUnlockScreen(func() {
		mu.Lock()
		lockPaused = false
		idlePaused = false
		mu.Unlock()
		applyState("屏幕已解锁")
	})

	u.OnPowerSettingChanged = func() {
		cfg, err := st.GetSettings()
		if err != nil || !cfg.PauseOnSleepOrIdle {
			mu.Lock()
			idlePaused = false
			mu.Unlock()
		}
		applyState("电源策略已更新")
	}

	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		offSuspend()
		offResume()
		offLock()
		offUnlock()
		stopOnce.Do(func() { close(stopCh) })
	})

	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				cfg, err := st.GetSettings()
				if err != nil || !cfg.PauseOnSleepOrIdle {
					mu.Lock()
					wasIdle := idlePaused
					idlePaused = false
					mu.Unlock()
					if wasIdle {
						applyState("已关闭空闲暂停")
					}
					continue
				}
				thresholdMin := cfg.IdlePauseMinutes
				if thresholdMin <= 0 {
					thresholdMin = 15
				}
				idle := mygo.Power.IdleTime()
				nowIdle := idle >= time.Duration(thresholdMin)*time.Minute
				mu.Lock()
				changed := idlePaused != nowIdle || (nowIdle && idleMinutes != thresholdMin)
				idlePaused = nowIdle
				idleMinutes = thresholdMin
				mu.Unlock()
				if changed {
					if nowIdle {
						applyState("")
					} else {
						applyState("检测到用户操作")
					}
				}
			}
		}
	}()
}
