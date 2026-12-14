package gui

import (
	"fmt"
	"strconv"
	"strings"

	"dfrmanager/internal/state"
	"dfrmanager/options"
	"dfrmanager/pkg/dfrconfig"
	"dfrmanager/pkg/gazeshm"
	"dfrmanager/pkg/proton"
	"dfrmanager/pkg/qvfrconfig"

	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu"
	"github.com/harukizmoe/mayu/theme"
)

func vrText(s state.Snapshot) string {
	switch s.VR {
	case state.VRSearching:
		return "SteamVR を待っています"
	case state.VRConnected:
		return "接続済み (ダッシュボードに表示中)"
	case state.VRError:
		return "エラー: " + s.VRErr
	}
	return "無効"
}

func gazeText(s state.Snapshot) string {
	switch s.Gaze {
	case state.GazeTracking:
		return fmt.Sprintf("取得中  左 (%.2f, %.2f)  右 (%.2f, %.2f)", s.GazeU[0], s.GazeV[0], s.GazeU[1], s.GazeV[1])
	case state.GazeInvalid:
		return "書き込み元は動作中ですが、有効な視線がありません"
	case state.GazeStale:
		return "視線ファイルが更新されていません (書き込み元が停止)"
	}
	return "視線ファイルがありません"
}

// actions is a row of buttons under a card's text.
func actions(c *ui.Context, body func()) {
	ui.Row(c).FillWidth().Gap(8).Padding(4, 0, 0, 0).AlignItems(ui.Center).Wrap().Children(body)
}

// mono shows text as it is, in a box: a command line or a program's output.
func mono(c *ui.Context, t *theme.Theme, text string) {
	ui.Box(c).FillWidth().Padding(10, 12).Radius(theme.CornerSmall).
		Background(t.Scheme.SurfaceContainerHighest).Children(func() {
		ui.Text(c, text).FontSize(sizeSmall).TextColor(t.Scheme.OnSurface).Selectable()
	})
}

// statusPage says whether everything gaze-driven VRS needs is in place.
func (a *App) statusPage(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	a.header(c, t, func() {
		outlinedButton(c, "再確認").Icon(iconRefresh).Disabled(a.scanning).OnClick(a.scan)
	})

	patched := a.patchedCount()
	switch {
	case snap.ConfigErr != "":
		banner(c, t, bannerError, "設定ファイルを書き込めませんでした", snap.ConfigErr)
	case snap.QVFRErr != "":
		banner(c, t, bannerError, "Quad View の設定ファイルを書き込めませんでした", snap.QVFRErr)
	case a.scanned && patched == 0:
		banner(c, t, bannerWarning, "パッチ版 DXVK が入っていません",
			"「パッチ」で、VRChat に使う Proton にパッチを当ててください。")
	case a.opt.GazeSource == options.SourceSteamVR && snap.Gaze != state.GazeTracking:
		a.steamGazeBanner(c, t, snap)
	case snap.Gaze == state.GazeMissing || snap.Gaze == state.GazeStale:
		banner(c, t, bannerWarning, "視線ブリッジが動いていません",
			"「視線ブリッジ」で起動してください。視線が届くまで、ゲームは全画面をフル解像度で描きます。")
	case snap.Gaze == state.GazeInvalid:
		banner(c, t, bannerInfo, "視線を待っています",
			"ブリッジは動いています。ヘッドセットを WiVRn に接続し、アイトラッキングを有効にしてください。")
	default:
		banner(c, t, bannerSuccess, "準備ができています",
			"視線が届いています。パッチ版 DXVK を入れた Proton で VRChat を起動すると、視線に合わせて描画解像度が変わります。")
	}

	card(c, t, iconDownload, "DXVK", "", func() {
		switch {
		case !a.scanned:
			meta(c, t, "Proton を探しています…")
		case patched == 0:
			meta(c, t, fmt.Sprintf("Proton %d 個のうち、パッチ版が入っているものはありません。", len(a.protons)))
		default:
			for _, p := range a.protons {
				if p.status.Patched {
					meta(c, t, "パッチ版 ("+variantLabel(p.status.Variant)+"): "+p.Name+statusNote(p))
				}
			}
		}
		actions(c, func() {
			outlinedButton(c, "パッチを開く").OnClick(func() { a.show(pageInstall) })
		})
	})

	card(c, t, iconEye, "視線", "", func() {
		meta(c, t, "状態: "+gazeText(snap))
		if snap.BridgeErr != "" {
			meta(c, t, "ブリッジの終了理由: "+snap.BridgeErr)
		}
		actions(c, func() { a.bridgeButtons(c) })
	})

	if a.opt.QuadView() {
		card(c, t, iconQuad, "現在の Quad View 設定", "", func() {
			q := a.opt.QVFR
			if !q.Enabled {
				meta(c, t, "オフ (ゲームは通常どおり描画します)")
			} else {
				meta(c, t, fmt.Sprintf("全体 %.0f%%  /  注視の範囲 %.0f%%  /  注視の解像度 %.0f%%", q.Scale*100, q.Focus*100, q.FocusScale*100))
			}
			meta(c, t, "設定ファイル: "+a.opt.QVFRPath)
			actions(c, func() {
				outlinedButton(c, "DFR 設定を開く").OnClick(func() { a.show(pageDFR) })
			})
		})
	}

	if !a.opt.QuadView() {
		card(c, t, iconTune, "現在の DFR 設定", "", func() {
			d := a.opt.DFR
			meta(c, t, fmt.Sprintf("フル解像度 %.0f%%  /  2×2 まで %.0f%%  /  外周 %s", d.FullArea, d.MidArea, coarseLabel(d.Coarse)))
			meta(c, t, "設定ファイル: "+a.opt.ConfigPath)
			actions(c, func() {
				outlinedButton(c, "DFR 設定を開く").OnClick(func() { a.show(pageDFR) })
			})
		})
	}

	card(c, t, iconHeadset, "SteamVR", "", func() {
		meta(c, t, "状態: "+vrText(snap))
	})
}

// statusNote is what to add to a patched Proton's name.
func statusNote(p found) string {
	switch {
	case p.status.Err != "":
		return " (確認できません)"
	case p.status.Current:
		return " (最新)"
	}
	return ""
}

// bridgeButtons start and stop the bridge.
func (a *App) bridgeButtons(c *ui.Context) {
	if a.bridgeRunning() {
		outlinedButton(c, "ブリッジを停止").Icon(iconStop).OnClick(func() {
			if a.StopBridge != nil {
				a.StopBridge()
			}
		})
		return
	}
	filledButton(c, "ブリッジを起動").Icon(iconPlay).OnClick(func() {
		if a.StartBridge == nil {
			return
		}
		if err := a.StartBridge(); err != nil {
			a.toastError(c, "ブリッジを起動できませんでした", err)
		}
	})
}

// installPage patches a Proton with the patched DXVK and takes it out again.
func (a *App) installPage(c *ui.Context, t *theme.Theme) {
	a.header(c, t, func() {
		outlinedButton(c, "再スキャン").Icon(iconRefresh).Disabled(a.scanning).OnClick(a.scan)
	})

	switch {
	case a.scanned && len(a.protons) == 0:
		banner(c, t, bannerWarning, "Proton が見つかりません", "Steam で Proton を入れるか、下で Proton のフォルダを指定してください。")
	case a.scanned && len(a.patchDirs) == 0:
		banner(c, t, bannerWarning, "このマネージャーにはパッチが埋め込まれていません",
			"「パッチを当てる」から、d3d11.dll と dxgi.dll が入ったフォルダ、またはリリースの zip を選んでください。")
	case a.opt.QuadView() && !a.quadReady():
		banner(c, t, bannerWarning, "Quad View に対応したパッチが当たっていません",
			"DFR 設定の方式が Quad View になっています。VRChat に使う Proton に、Quad View に対応したパッチを当ててください。")
	default:
		banner(c, t, bannerInfo, "Proton の DXVK にパッチを当てます",
			"「パッチを当てる」で当てるパッチを選びます。d3d11.dll と dxgi.dll をパッチ版に置き換え、元のファイルは同じ場所に保管します。Proton を更新すると元に戻るので、そのときは当て直してください。")
	}

	for _, p := range a.protons {
		a.protonCard(c.Key(p.Target), t, p)
	}

	card(c, t, iconFolder, "ほかの Proton", "一覧にない Proton は、そのフォルダ (proton ファイルがある場所) を指定します。", func() {
		a.pathField(c, t, &a.customProton, "Proton のフォルダ", PickFolder)
		actions(c, func() {
			tonalButton(c, "一覧に追加").Disabled(a.customProton == "").OnClick(a.scan)
		})
	})

	card(c, t, iconCopy, "VRChat の起動オプション",
		"Steam の VRChat のプロパティ → 起動オプションに貼り付けます。DFR 設定の方式 ("+modeLabel(a.opt.Variant)+") に合わせた内容です。方式を変えたら貼り直してください。", func() {
			mono(c, t, a.launchOptions())
			actions(c, func() {
				tonalButton(c, "コピー").Icon(iconCopy).OnClick(func() {
					if a.Copy == nil {
						return
					}
					if err := a.Copy(a.launchOptions()); err != nil {
						a.toastError(c, "コピーできませんでした", err)
						return
					}
					a.toastOK(c, "起動オプションをコピーしました")
				})
			})
		})
}

// patchMenu is the list a card's button opens to choose what to patch with:
// the patches built in, and DLLs from a folder or an archive.
func (a *App) patchMenu(c *ui.Context, anchor ui.Element, p found, copy bool) {
	key := p.Target + "/patch"
	if copy {
		key = p.Target + "/copy"
	}
	open := a.menu(key)
	if anchor.Clicked() && !anchor.IsDisabled() {
		*open = true
	}
	mayu.Menu(c.Key(key), anchor, open, func(m *mayu.MenuPanel) {
		for _, patch := range a.patches {
			dir := a.patchDirs[patch.ID]
			m.Item(patch.Name, mayu.MenuItemOptions{Icon: iconDownload, Disabled: dir == "", OnClick: func() {
				a.patch(c, p.Install, copy, func() (string, error) { return dir, nil })
			}})
		}
		if len(a.patches) > 0 {
			m.Divider()
		}
		m.Item("フォルダから選ぶ…", mayu.MenuItemOptions{Icon: iconFolder, OnClick: func() {
			a.patchFrom(c, p.Install, copy, PickFolder)
		}})
		m.Item("zip から選ぶ…", mayu.MenuItemOptions{Icon: iconFolder, OnClick: func() {
			a.patchFrom(c, p.Install, copy, PickFile)
		}})
	})
}

// protonCard is one Proton: what its DXVK is, and what can be done to it.
func (a *App) protonCard(c *ui.Context, t *theme.Theme, p found) {
	st := p.status
	state := "パッチなし (Proton 標準の DXVK)"
	switch {
	case st.Err != "":
		state = "確認できません: " + st.Err
	case st.Patched && p.patch != "":
		state = "パッチ済み (" + a.patchName(p.patch) + ")"
	case st.Patched:
		state = "パッチ済み (" + variantLabel(st.Variant) + "。このマネージャーのものとは別のビルド)"
	case st.Backup:
		state = "パッチなし (Proton の更新で元に戻りました)"
	}
	card(c, t, iconEngine, p.Name, "", func() {
		meta(c, t, p.Dir)
		meta(c, t, "状態: "+state)
		if !p.Writable {
			meta(c, t, "システムの Proton です。変更には管理者の認証が必要で、パッケージの更新で元に戻ります。")
		}
		if st.Patched && !st.Backup {
			meta(c, t, "元の DLL の保管がありません。元に戻すには Proton を入れ直してください。")
		}
		busy := a.working != "" || a.picking
		actions(c, func() {
			if a.working == p.Target {
				meta(c, t, "処理しています… (コピーには時間がかかることがあります)")
				return
			}
			// What to patch with is chosen from the list the button opens.
			label := "パッチを当てる"
			if st.Patched {
				label = "パッチを変える"
			}
			install := filledButton(c, label).Icon(iconDownload).Disabled(busy)
			install.Element.Label(p.Name + ": " + label)
			a.patchMenu(c, install.Element, p, false)
			// A Proton already made for this is patched in place.
			if !strings.HasSuffix(p.Name, proton.CloneSuffix) {
				dup := tonalButton(c, "コピーしてパッチ").Icon(iconCopy).Disabled(busy)
				dup.Element.Label(p.Name + ": コピーしてパッチ")
				mayu.Tooltip(c, dup.Element, "この Proton は変えずに、"+proton.CloneName(p.Name)+" という名前のコピーを作ってパッチを当てます。")
				a.patchMenu(c, dup.Element, p, true)
			}
			if st.Patched && st.Backup {
				undo := outlinedButton(c, "元に戻す").Icon(iconUndo).Disabled(busy)
				undo.Element.Label(p.Name + " を元に戻す")
				undo.OnClick(func() {
					a.change(c, p.Install, " を元に戻しました", p.Install.Uninstall)
				})
			}
		})
	})
}

var coarseOptions = []mayu.SelectOption[string]{
	{Value: dfrconfig.CoarseAuto, Label: "自動 (GPU が対応する最も粗いレート)"},
	{Value: dfrconfig.Coarse2x2, Label: "2×2"},
	{Value: dfrconfig.Coarse2x4, Label: "2×4"},
	{Value: dfrconfig.Coarse4x2, Label: "4×2"},
	{Value: dfrconfig.Coarse4x4, Label: "4×4"},
}

func coarseLabel(v string) string {
	if v == dfrconfig.CoarseAuto {
		return "自動"
	}
	for _, o := range coarseOptions {
		if o.Value == v {
			return o.Label
		}
	}
	return "レートコード " + v
}

// modeLabel names a way of drawing.
func modeLabel(v string) string {
	if v == proton.VariantQVFR {
		return "Quad View"
	}
	return "VRS"
}

// modeCard chooses how the game draws: which decides the build of DXVK that
// is patched in and the launch options.
func (a *App) modeCard(c *ui.Context, t *theme.Theme) {
	card(c, t, iconEngine, "方式", "視線に合わせて描画を軽くする方法です。", func() {
		before := a.variantIdx
		segmented(c, t, &a.variantIdx, "VRS", "Quad View (実験的)")
		if a.variantIdx != before {
			a.opt.Variant = variants[a.variantIdx]
			a.apply(c)
			a.scan()
		}
		if a.opt.QuadView() {
			meta(c, t, "片目を「粗い全体」と「視線まわりの細かい部分」の 2 枚に分けて描きます。実験的で、場面によっては通常より遅くなります。")
		} else {
			meta(c, t, "視線から離れた部分のシェーディングレートを下げます。通常はこちらを使います。")
		}
		if a.opt.QuadView() && !a.quadReady() {
			meta(c, t, "Quad View に対応したパッチが当たった Proton がありません。「パッチ」で対応したパッチを当ててください。")
		}
		meta(c, t, "Quad View を選んだときの起動オプションは両方の方式を有効にするので、それで起動したゲームは、ここや SteamVR のパネルで方式を変えるとその場で切り替わります。VRS の起動オプションで起動したゲームを Quad View にするには、起動オプションを貼り直して VRChat を起動し直してください。Proton に入っているパッチが方式に対応している必要があります。")
		actions(c, func() {
			outlinedButton(c, "パッチを開く").OnClick(func() { a.show(pageInstall) })
		})
	})
}

// dfrPage sets how the game draws and what DXVK follows while it runs.
func (a *App) dfrPage(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	d := &a.opt.DFR
	a.header(c, t, func() {
		outlinedButton(c, "初期値に戻す").OnClick(func() {
			// Of the way chosen: the other's settings are not on the page.
			if a.opt.QuadView() {
				a.opt.QVFR = qvfrconfig.New()
				// The size is SteamVR's where it is taken from there.
				a.opt.TakeEyeSize(snap.EyeWidth, snap.EyeHeight)
				a.loadQVFR()
			} else {
				*d = dfrconfig.New()
				a.loadDFR()
			}
			a.apply(c)
		})
	})

	if a.opt.QuadView() {
		a.qvfrCards(c, t, snap)
		return
	}

	if snap.ConfigErr != "" {
		banner(c, t, bannerError, "設定ファイルを書き込めませんでした", snap.ConfigErr)
	} else {
		banner(c, t, bannerInfo, "変更はすぐゲームに反映されます",
			"起動中の VRChat はすぐに新しい値を読み込みます。再起動は要りません。SteamVR のダッシュボードからも変更できます。")
	}

	a.modeCard(c, t)

	card(c, t, iconTune, "解像度の範囲", "片目の画像に対する割合です。視線を中心に、内側ほど細かく描きます。", func() {
		a.slider(c, &a.fullArea, 5, 100, "フル解像度の範囲", "%.0f %%", func() {
			d.FullArea = a.fullArea
			// The middle area holds the full one.
			if d.MidArea < d.FullArea {
				d.MidArea, a.midArea = d.FullArea, d.FullArea
			}
		})
		a.slider(c, &a.midArea, 5, 100, "2×2 までの範囲", "%.0f %%", func() {
			d.MidArea = a.midArea
			if d.FullArea > d.MidArea {
				d.FullArea, a.fullArea = d.MidArea, d.MidArea
			}
		})
		meta(c, t, "「2×2 までの範囲」の外側は、下の外周レートで描きます。78% を超えると円が画像からはみ出し、四隅だけが粗くなります。")
		// A rate code the list does not have stays chosen, under its number.
		opts := coarseOptions
		known := false
		for _, o := range opts {
			known = known || o.Value == d.Coarse
		}
		if !known {
			opts = append([]mayu.SelectOption[string]{{Value: d.Coarse, Label: "(保存済みのレートコード " + d.Coarse + ")"}}, opts...)
		}
		before := d.Coarse
		selectField(c, t, &d.Coarse, "外周のシェーディングレート", opts)
		if d.Coarse != before {
			a.apply(c)
		}
	})

	card(c, t, iconEye, "デバッグ表示", "範囲と視線の位置をゲームの画面に描きます。調整が終わったら切ってください。", func() {
		settingRow(c, t, "境界フレーム", "緑がフル解像度の範囲、橙が 2×2 までの範囲の境界です。", func() {
			if toggle(c, t, &a.frameOn) {
				d.Frame = 0
				if a.frameOn {
					d.Frame = int(a.frame)
				}
				a.apply(c)
			}
		})
		if a.frameOn {
			a.slider(c, &a.frame, 2, 16, "フレームの太さ", "%.0f px", func() { d.Frame = int(a.frame) })
		}
		settingRow(c, t, "視線ドット", "DXVK が使っている視線の位置に点を描きます (左右並びの描画のみ)。", func() {
			if toggle(c, t, &d.Dot) {
				a.apply(c)
			}
		})
		if d.Dot {
			a.slider(c, &a.dotRadius, 4, 80, "ドットの大きさ", "%.0f px", func() { d.DotRadius = int(a.dotRadius) })
		}
	})

	card(c, t, iconHeadset, "視線がないとき", "ヘッドセットを外している間などの描画です。", func() {
		settingRow(c, t, "全体の解像度を下げる", "視線が届かない状態が続くと、画面全体を外周のシェーディングレートで描きます。視線の書き込み元が止まっているときは下げません。", func() {
			if toggle(c, t, &d.Idle) {
				a.apply(c)
			}
		})
		if d.Idle {
			a.slider(c, &a.idleDelay, 0.5, 10, "下げるまでの時間", "%.1f 秒", func() { d.IdleDelay = a.idleDelay })
			meta(c, t, "まばたきや一瞬の見失いでは下がらないよう、少し待ってから切り替えます。視線が戻るとすぐ元に戻ります。SteamVR から視線を読んでいて、ヘッドセットがまぶたの開きを伝える場合は、目を閉じている間も下げます。")
		}
	})

	card(c, t, iconSettings, "視線の補正", "範囲が視線とずれるときに使います。VRChat は「上下を反転」をオンにします。", func() {
		settingRow(c, t, "上下を反転", "", func() {
			if toggle(c, t, &d.FlipY) {
				a.apply(c)
			}
		})
		settingRow(c, t, "左右の目を入れ替える", "", func() {
			if toggle(c, t, &d.SwapEyes) {
				a.apply(c)
			}
		})
		a.slider(c, &a.gainY, 0.5, 2, "上下の動きの倍率", "%.2f", func() { d.GainY = a.gainY })
	})
}

var sampleOptions = []mayu.SelectOption[int]{
	{Value: 1, Label: "なし"},
	{Value: 2, Label: "2×"},
	{Value: 4, Label: "4×"},
	{Value: 8, Label: "8×"},
}

// qvfrCards are the DFR page for quad views: what the quad-view build
// follows while the game runs.
func (a *App) qvfrCards(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	q := &a.opt.QVFR

	if snap.QVFRErr != "" {
		banner(c, t, bannerError, "設定ファイルを書き込めませんでした", snap.QVFRErr)
	} else {
		banner(c, t, bannerWarning, "実験的な機能です",
			"変更は 1 秒以内に起動中の VRChat へ反映されます。場面によっては通常より遅くなるので、オンとオフでフレームレートを比べてください。")
	}

	a.modeCard(c, t)

	card(c, t, iconQuad, "Quad View", "片目を「粗い全体」と「視線まわりの細かい部分」の 2 枚に分けて描き、あとで 1 枚に合成します。", func() {
		settingRow(c, t, "Quad View で描画する", "オフにすると、ゲームを起動したまま通常の描画に戻ります。", func() {
			if toggle(c, t, &q.Enabled) {
				a.apply(c)
			}
		})
		a.slider(c, &a.quadScale, qvfrconfig.ScaleMin*100, 100, "全体の解像度", "%.0f %%", func() { q.Scale = a.quadScale / 100 })
		a.slider(c, &a.quadFocus, qvfrconfig.FocusMin*100, 100, "注視の範囲", "%.0f %%", func() { q.Focus = a.quadFocus / 100 })
		a.slider(c, &a.quadFocusScale, qvfrconfig.ScaleMin*100, 100, "注視の解像度", "%.0f %%", func() { q.FocusScale = a.quadFocusScale / 100 })
		meta(c, t, "どれも片目の画像の一辺に対する割合です。「全体の解像度」50% は画素数で 4 分の 1 になります。")
		a.slider(c, &a.quadFade, 0, 64, "境界のぼかし", "%.0f px", func() { q.Fade = int(a.quadFade) })
	})

	card(c, t, iconHeadset, "ゲームの描画先", "Quad View は、ここで指定した大きさとアンチエイリアスに一致する描画にだけ使われます。合っていないと何も変わりません。", func() {
		settingRow(c, t, "大きさを SteamVR から自動で取り込む", "SteamVR の「片目あたりの解像度」を使い、SteamVR で変えるとこちらも変わります。オフにすると手動で指定します。", func() {
			if toggle(c, t, &a.opt.QVFRAutoSize) {
				// Taken at once where SteamVR is up; otherwise when it is.
				a.opt.TakeEyeSize(snap.EyeWidth, snap.EyeHeight)
				a.apply(c)
				a.loadQVFR()
			}
		})
		if a.opt.QVFRAutoSize {
			meta(c, t, fmt.Sprintf("片目の大きさ: %d × %d px", q.EyeWidth, q.EyeHeight))
			switch {
			case snap.EyeWidth > 0 && (snap.EyeWidth != q.EyeWidth || snap.EyeHeight != q.EyeHeight):
				meta(c, t, fmt.Sprintf("SteamVR の大きさ (%d × %d px) は使える範囲の外なので、取り込んでいません。", snap.EyeWidth, snap.EyeHeight))
			case snap.EyeWidth > 0:
				meta(c, t, "SteamVR から取り込んだ値です。")
			default:
				meta(c, t, "SteamVR につながっていないので、前の値のままです。つながると取り込みます。")
			}
			meta(c, t, "VRChat が実際に描く大きさと違う場合は、オフにして、VRChat のログ (DXVK_LOG_LEVEL=info) の QVFR skipped の行にある大きさを指定してください。")
		} else {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Grow(1).Basis(0).Children(func() { textField(c, t, &a.eyeWidth, "片目の幅 (px)", "") })
				ui.Box(c).Grow(1).Basis(0).Children(func() { textField(c, t, &a.eyeHeight, "片目の高さ (px)", "") })
			})
			w, errW := strconv.Atoi(strings.TrimSpace(a.eyeWidth))
			h, errH := strconv.Atoi(strings.TrimSpace(a.eyeHeight))
			valid := errW == nil && errH == nil && w >= 1 && w <= qvfrconfig.EyeWidthMax && h >= 1 && h <= qvfrconfig.EyeHeightMax
			if !valid {
				meta(c, t, fmt.Sprintf("幅は 1〜%d、高さは 1〜%d の整数で指定します。", qvfrconfig.EyeWidthMax, qvfrconfig.EyeHeightMax))
			}
			meta(c, t, "SteamVR の「片目あたりの解像度」と同じ値です。VRChat のログ (DXVK_LOG_LEVEL=info) の QVFR skipped の行でも確認できます。")
			actions(c, func() {
				tonalButton(c, "大きさを適用").Disabled(!valid || (w == q.EyeWidth && h == q.EyeHeight)).OnClick(func() {
					q.EyeWidth, q.EyeHeight = w, h
					a.apply(c)
					a.loadQVFR()
				})
			})
		}
		before := q.Samples
		selectField(c, t, &q.Samples, "アンチエイリアス (MSAA)", sampleOptions)
		if q.Samples != before {
			a.apply(c)
		}
		meta(c, t, "VRChat のグラフィック設定のアンチエイリアスと同じ値にします。ここを変えてもゲームの設定は変わりません。")
	})

	card(c, t, iconEye, "視線とデバッグ表示", "", func() {
		settingRow(c, t, "注視の範囲を中央に固定する", "視線を使わず、画面の中央を細かく描きます。表示の確認に使います。", func() {
			if toggle(c, t, &q.FixedGaze) {
				a.apply(c)
			}
		})
		settingRow(c, t, "注視の範囲の枠", "細かく描いている範囲の境界に枠を描きます。調整が終わったら切ってください。", func() {
			if toggle(c, t, &q.Outline) {
				a.apply(c)
			}
		})
		meta(c, t, "視線ファイル: "+a.opt.GazePath+" (VRS と共用)")
	})
}

// bridgePage runs the process that publishes gaze.
func (a *App) bridgePage(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	b := &a.opt.Bridge
	steam := a.opt.GazeSource == options.SourceSteamVR
	a.header(c, t, func() {
		if !steam {
			a.bridgeButtons(c)
		}
	})

	switch {
	case steam:
		a.steamGazeBanner(c, t, snap)
	case snap.BridgeErr != "":
		banner(c, t, bannerError, "ブリッジが終了しました", snap.BridgeErr+"  下の出力を確認してください。")
	case snap.Gaze == state.GazeTracking:
		banner(c, t, bannerSuccess, "視線が届いています", gazeText(snap))
	case a.bridgeRunning() || snap.Gaze == state.GazeInvalid:
		banner(c, t, bannerInfo, "視線を待っています",
			"ブリッジは OpenXR ランタイムに 2 秒おきに接続を試みます。ヘッドセットを WiVRn に接続し、アイトラッキングを有効にしてください。")
	default:
		banner(c, t, bannerWarning, "ブリッジは停止しています", "起動すると、OpenXR から視線を読んで DXVK に渡します。プレイ中は動かしたままにします。")
	}

	card(c, t, iconEye, "視線", "", func() {
		meta(c, t, "状態: "+gazeText(snap))
		meta(c, t, "視線ファイル: "+a.opt.GazePath)
	})

	card(c, t, iconTune, "視線の取得元", "視線ファイルに書き込むのはどちらか一方です。", func() {
		before := a.sourceIdx
		segmented(c, t, &a.sourceIdx, "OpenXR ブリッジ", "SteamVR")
		if a.sourceIdx != before {
			a.opt.GazeSource = sources[a.sourceIdx]
			// The file has one writer: the bridge lets it go first.
			if a.opt.GazeSource == options.SourceSteamVR && a.StopBridge != nil {
				a.StopBridge()
			}
			a.apply(c)
		}
		if steam {
			meta(c, t, "SteamVR をランタイムに使うとき (Steam Link など) 向けです。マネージャーが SteamVR から左右の目の注視点を直接読み、ブリッジは使いません。SteamVR 側で、アイトラッキングをほかのアプリと共有する設定を有効にしてください。")
		} else {
			meta(c, t, "WiVRn / Monado など OpenXR ランタイム向けです。openxr-gaze-bridge が視線を読みます。")
		}
	})
	if steam {
		return
	}

	card(c, t, iconEngine, "実行ファイル", "openxr-gaze-bridge の場所です。scripts/build-openxr-bridge.sh でビルドすると dist/gaze にできます。", func() {
		a.pathField(c, t, &a.bridgePath, "ブリッジの場所", PickFile)
		actions(c, func() {
			tonalButton(c, "適用").Disabled(a.bridgePath == b.Path).OnClick(func() {
				b.Path = strings.TrimSpace(a.bridgePath)
				a.bridgePath = b.Path
				a.apply(c)
			})
		})
		settingRow(c, t, "マネージャーと一緒に起動する", "", func() {
			if toggle(c, t, &b.AutoStart) {
				a.apply(c)
			}
		})
		settingRow(c, t, "詳しい出力", "視線が無効な理由を出力します。次の起動から反映されます。", func() {
			if toggle(c, t, &b.Verbose) {
				a.apply(c)
			}
		})
		a.slider(c, &a.fixation, 0, 5, "注視距離", "%.1f m", func() { b.Distance = a.fixation })
		meta(c, t, "0 は無限遠です。近くを見ることが多いときに 1 m 前後にすると、左右の目のずれが減ります。次の起動から反映されます。")
	})

	card(c, t, iconList, "出力", "", func() {
		out := "(まだ出力はありません)"
		if a.Bridge != nil {
			if text := a.Bridge.Output(); text != "" {
				out = text
			}
		}
		// The end is what matters: the newest lines.
		lines := strings.Split(out, "\n")
		if len(lines) > 40 {
			lines = lines[len(lines)-40:]
		}
		mono(c, t, strings.Join(lines, "\n"))
	})
}

// steamGazeBanner says how reading gaze from SteamVR goes.
func (a *App) steamGazeBanner(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	switch {
	case snap.Direct == state.DirectError:
		banner(c, t, bannerError, "視線ファイルに書き込めません", snap.DirectErr)
	case snap.VR != state.VRConnected:
		banner(c, t, bannerWarning, "SteamVR に接続していません",
			"SteamVR が起動すると接続し、視線の書き込みを始めます。状態: "+vrText(snap))
	case snap.Direct == state.DirectTracking:
		banner(c, t, bannerSuccess, "視線が届いています", gazeText(snap))
	case snap.Direct == state.DirectShut:
		banner(c, t, bannerInfo, "目を閉じています",
			"目を開けるまで視線を渡さず、ゲームは全体を外側のレートで描きます。")
	default:
		banner(c, t, bannerInfo, "SteamVR から視線が届いていません",
			"ヘッドセットのアイトラッキングと、SteamVR (Steam Link) の「アイトラッキングをほかのアプリと共有する」設定を確認してください。それまでゲームは全画面をフル解像度で描きます。")
	}
}

// overlayPage sets up the panel in SteamVR's dashboard.
func (a *App) overlayPage(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	o := &a.opt.Overlay
	a.header(c, t, nil)

	banner(c, t, bannerInfo, "SteamVR のダッシュボードから設定を変えられます",
		"SteamVR のダッシュボードを開くと、下のバーに DFR Manager のタブが増えます。レーザーでボタンを押すと、解像度の範囲や外周レート、デバッグ表示をその場で変えられます。")

	card(c, t, iconHeadset, "ダッシュボードのパネル", "", func() {
		meta(c, t, "状態: "+vrText(snap))
		settingRow(c, t, "パネルを有効にする", "SteamVR が起動したら接続し、ダッシュボードにタブを追加します。SteamVR を自分から起動することはありません。", func() {
			if toggle(c, t, &o.Enabled) {
				a.apply(c)
			}
		})
		a.slider(c, &a.panelWidth, options.OverlayWidthMin, options.OverlayWidthMax, "パネルの幅", "%.1f m", func() { o.Width = a.panelWidth })
		meta(c, t, "ダッシュボードに出るパネルの大きさです。開いたまま変えられます。")
	})
}

// settingsPage is the manager's own settings.
func (a *App) settingsPage(c *ui.Context, t *theme.Theme) {
	o := a.opt
	a.header(c, t, nil)

	card(c, t, iconSettings, "外観", "", func() {
		before := a.themeIdx
		segmented(c, t, &a.themeIdx, "システム", "ライト", "ダーク")
		if a.themeIdx != before {
			o.Appearance.Theme = themes[a.themeIdx]
			if a.ThemeChanged != nil {
				a.ThemeChanged(o.Appearance.Theme)
			}
			a.apply(c)
		}
		settingRow(c, t, "ダイナミックカラー", "デスクトップのアクセントカラーから配色を作ります。", func() {
			if toggle(c, t, &o.Appearance.DynamicColor) {
				a.apply(c)
			}
		})
	})

	card(c, t, iconFolder, "ファイルの場所",
		"Steam のコンテナから /dev/shm が見えないときは、ホームの下など両方から見える場所に変えます。変えたあとは「インストール」の起動オプションを貼り直し、ブリッジを起動し直してください。", func() {
			textField(c, t, &a.configPath, "設定ファイル", "")
			textField(c, t, &a.gazePath, "視線ファイル", "")
			if o.QuadView() {
				textField(c, t, &a.qvfrPath, "Quad View の設定ファイル", "")
			}
			actions(c, func() {
				same := a.configPath == o.ConfigPath && a.gazePath == o.GazePath && a.qvfrPath == o.QVFRPath
				tonalButton(c, "適用").Disabled(same).OnClick(func() {
					o.ConfigPath, o.GazePath = strings.TrimSpace(a.configPath), strings.TrimSpace(a.gazePath)
					o.QVFRPath = strings.TrimSpace(a.qvfrPath)
					if o.QVFRPath == "" {
						o.QVFRPath = qvfrconfig.DefaultPath
					}
					a.qvfrPath = o.QVFRPath
					if o.ConfigPath == "" {
						o.ConfigPath = dfrconfig.DefaultPath
					}
					if o.GazePath == "" {
						o.GazePath = gazeshm.DefaultPath
					}
					a.configPath, a.gazePath = o.ConfigPath, o.GazePath
					a.apply(c)
				})
				textButton(c, "既定に戻す").OnClick(func() {
					a.configPath, a.gazePath = dfrconfig.DefaultPath, gazeshm.DefaultPath
					a.qvfrPath = qvfrconfig.DefaultPath
				})
			})
		})
}
