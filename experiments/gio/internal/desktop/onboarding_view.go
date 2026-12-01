package desktop

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func (p *onboardingPage) layout(gtx layout.Context, view ui.View, prefs *preferenceState, brand widget.Image) layout.Dimensions {
	size := gtx.Constraints.Max
	if p.form && prefs.ready && ui.WidthAtLeast(gtx, size.X, 980) {
		return p.layoutGuided(gtx, view, prefs, brand)
	}
	width := min(size.X-gtx.Dp(48), gtx.Dp(690))
	origin := image.Pt((size.X-width)/2, gtx.Dp(16))
	stack := op.Offset(origin).Push(gtx.Ops)
	defer stack.Pop()
	gtx.Constraints.Max = image.Pt(width, size.Y-2*origin.Y)
	gtx.Constraints.Min = image.Pt(width, 0)
	gap := gtx.Dp(10)
	layout.Flex{Axis: layout.Vertical, Gap: gap}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(7)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(146), gtx.Dp(29)))
					return brand.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return view.Label(gtx, view.Language.Text(i18n.OnboardingTitle), 23, font.Medium, view.Colors.Ink)
				}),
			)
			origin.Y += dims.Size.Y + gap
			return dims
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if !p.form || !prefs.ready {
				return p.layoutStatus(gtx, view, prefs)
			}
			return p.layoutForm(gtx, view, prefs, origin)
		}),
	)
	return layout.Dimensions{Size: size}
}

// The wide first-use surface follows the shipped app's two-column guide:
// explanation and restore on the left, language and ordered setup on the right.
// The same draft controls and application transaction serve both sizes.
func (p *onboardingPage) layoutGuided(gtx layout.Context, view ui.View, prefs *preferenceState, brand widget.Image) layout.Dimensions {
	size := gtx.Constraints.Max
	width := min(size.X-gtx.Dp(48), gtx.Dp(1040))
	x := (size.X - width) / 2
	pad := gtx.Dp(16)
	area := gtx
	area.Constraints = layout.Exact(image.Pt(width, max(0, size.Y-2*pad)))
	at := image.Pt(x, pad)
	stack := op.Offset(at).Push(gtx.Ops)
	defer stack.Pop()
	view.Origin = at
	l := view.Language
	disabled := p.writing || prefs.busy || p.backup != nil && p.backup.busy()
	note := func(id i18n.MessageID) layout.Widget { return view.Message(l.Text(id), view.Colors.SecondaryInk) }
	plain := func(w layout.Widget) func(layout.Context, ui.View) layout.Dimensions {
		return func(g layout.Context, _ ui.View) layout.Dimensions { return w(g) }
	}
	cardNote := func(id i18n.MessageID, glyph ui.Glyph) func(layout.Context, ui.View) layout.Dimensions {
		return func(g layout.Context, v ui.View) layout.Dimensions {
			return v.Card(g, func(g layout.Context) layout.Dimensions {
				return layout.UniformInset(14).Layout(g, func(g layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: g.Dp(12)}.Layout(g,
						layout.Rigid(func(g layout.Context) layout.Dimensions {
							return v.IconTile(g, glyph, 36, ui.Mix(v.Colors.Surface, v.Colors.Category[0], .18), v.Colors.Category[0])
						}),
						layout.Flexed(1, note(id)))
				})
			})
		}
	}
	guide := func(g layout.Context, v ui.View) layout.Dimensions {
		return settingsFlow(g, v, 12,
			plain(func(g layout.Context) layout.Dimensions {
				g.Constraints = layout.Exact(image.Pt(g.Dp(146), g.Dp(29)))
				return brand.Layout(g)
			}),
			plain(v.Body(ui.TextLabel, l.Text(i18n.OnboardingDuration), v.Colors.Accent)),
			plain(v.Body(ui.TextPageTitle, l.Text(i18n.OnboardingGuideTitle), v.Colors.Ink)),
			plain(note(i18n.OnboardingValueProposition)),
			cardNote(i18n.OnboardingPrivacyGuide, lucide.Lock),
			cardNote(i18n.OnboardingNextStepGuide, lucide.Sparkles),
			func(g layout.Context, v ui.View) layout.Dimensions {
				if p.backup == nil || !p.backup.available() {
					return layout.Dimensions{}
				}
				return settingsParityCard(g, v, l.Text(i18n.BackupOnboardingTitle), func(g layout.Context, v ui.View) layout.Dimensions {
					return settingsFlow(g, v, 8, plain(note(i18n.BackupOnboardingHelp)), func(g layout.Context, v ui.View) layout.Dimensions {
						if disabled {
							g = g.Disabled()
						}
						return p.backup.restoreTrigger(g, v, restoreOnboarding)
					})
				})
			})
	}
	form := func(g layout.Context, v ui.View) layout.Dimensions {
		return settingsFlow(g, v, 12, func(g layout.Context, v ui.View) layout.Dimensions { return p.layoutLanguage(g, v, prefs) }, func(g layout.Context, v ui.View) layout.Dimensions {
			return settingsParityCard(g, v, l.Text(i18n.OnboardingGuideTitle), func(g layout.Context, v ui.View) layout.Dimensions {
				return settingsFlow(g, v, 12, plain(note(i18n.OnboardingGuideDescription)),
					func(g layout.Context, v ui.View) layout.Dimensions {
						if disabled {
							g = g.Disabled()
						}
						return p.layoutHousehold(g, v, v.Origin, true)
					},
					func(g layout.Context, v ui.View) layout.Dimensions {
						if disabled {
							g = g.Disabled()
						}
						g.Constraints.Max.Y = g.Dp(unit.Dp(min(180, max(95, len(p.members)*65+45))))
						return p.layoutMembers(g, v)
					},
					plain(note(i18n.OnboardingMemberHint)),
					func(g layout.Context, v ui.View) layout.Dimensions {
						id, ink := p.problem, v.Colors.ErrorInk
						if p.writing {
							id, ink = i18n.OnboardingSaving, v.Colors.SecondaryInk
						} else if prefs.err != nil {
							id = i18n.SettingsSaveError
						}
						if id == i18n.NoMessage {
							return layout.Dimensions{}
						}
						return v.Message(l.Text(id), ink)(g)
					},
					func(g layout.Context, v ui.View) layout.Dimensions {
						if disabled {
							g = g.Disabled()
						}
						if p.create.Clicked(g) {
							p.submit(v.TimeLocation)
							g.Execute(op.InvalidateCmd{})
						}
						return v.ButtonOf(&p.create, ui.ButtonSpec{Title: l.Text(i18n.OnboardingGetStarted), Name: l.Text(i18n.OnboardingCreate), Variant: ui.ButtonPrimary, Fill: true})(g)
					})
			})
		})
	}
	// Keep the entire form reachable on a short desktop window without
	// independently scrolling its field groups or losing popup anchoring.
	bounds := image.Rectangle{Min: at, Max: at.Add(area.Constraints.Max)}
	view.Overlay.ScrollOutsidePanel(area, &p.setupList, bounds)
	view.List(&p.setupList).Layout(area, 1, func(g layout.Context, _ int) layout.Dimensions {
		left := (g.Constraints.Max.X - g.Dp(30)) * 45 / 100
		right := g.Constraints.Max.X - g.Dp(30) - left
		v := view.WithScrollAnchors(&p.setupList)
		a := ui.Place(g, v, image.Pt(0, g.Dp(62)), left, guide)
		b := ui.Place(g, v, image.Pt(left+g.Dp(30), 0), right, form)
		return layout.Dimensions{Size: image.Pt(g.Constraints.Max.X, max(a.Size.Y+g.Dp(62), b.Size.Y))}
	})
	view.Overlay.OffsetScrollAnchor(&p.setupList, bounds)
	return layout.Dimensions{Size: size}
}

func (p *onboardingPage) layoutStatus(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	id, ink := i18n.OnboardingLoading, view.Colors.SecondaryInk
	failed := p.readFailed || (!prefs.ready && prefs.err != nil)
	if failed {
		id, ink = i18n.OnboardingReadFailed, view.Colors.ErrorInk
	}
	children := []layout.FlexChild{}
	if p.confirmed {
		children = append(children, layout.Rigid(view.Message(l.Text(i18n.OnboardingSaved), view.Colors.Ink)))
	}
	children = append(children, layout.Rigid(view.Message(l.Text(id), ink)))
	if failed {
		if p.retry.Clicked(gtx) {
			if p.readFailed {
				p.read()
			}
			if !prefs.ready && prefs.err != nil {
				prefs.reload()
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		children = append(children, layout.Rigid(view.Button(&p.retry, l.Text(i18n.HistoryRetry))))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(12)}.Layout(gtx, children...)
}

func (p *onboardingPage) layoutForm(gtx layout.Context, view ui.View, prefs *preferenceState, origin image.Point) layout.Dimensions {
	l := view.Language
	intro := view.Message(l.Text(i18n.OnboardingIntro), view.Colors.SecondaryInk)
	submit := false
	dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return fieldPosition(gtx, &origin, intro) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if p.writing || p.backup != nil && p.backup.busy() {
				gtx = gtx.Disabled()
			}
			columnGap := gtx.Dp(22)
			width := (gtx.Constraints.Max.X - columnGap) / 2
			return layout.Flex{Gap: columnGap}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
					return p.layoutHousehold(gtx, view, origin, false)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return p.layoutInitialMembers(gtx, view, prefs, origin.Add(image.Pt(width+columnGap, 0)))
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			id, ink := p.problem, view.Colors.ErrorInk
			if p.writing {
				id, ink = i18n.OnboardingSaving, view.Colors.SecondaryInk
			} else if prefs.err != nil {
				id = i18n.SettingsSaveError
			}
			if id == i18n.NoMessage {
				return layout.Dimensions{}
			}
			return view.Message(l.Text(id), ink)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.writing || prefs.busy || p.backup != nil && p.backup.busy() {
				gtx = gtx.Disabled()
			}
			submit = p.create.Clicked(gtx)
			return layout.Flex{Alignment: layout.Start, Gap: gtx.Dp(8)}.Layout(gtx,
				layout.Rigid(view.PrimaryButton(&p.create, l.Text(i18n.OnboardingCreate))),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if p.backup == nil {
						return layout.Dimensions{}
					}
					return p.backup.restoreTrigger(gtx, view, restoreOnboarding)
				}))
		}),
	)
	if submit {
		p.submit(view.TimeLocation)
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func fieldPosition(gtx layout.Context, origin *image.Point, draw layout.Widget) layout.Dimensions {
	dims := draw(gtx)
	origin.Y += dims.Size.Y + gtx.Dp(8)
	return dims
}

func (p *onboardingPage) layoutHousehold(gtx layout.Context, view ui.View, origin image.Point, guided bool) layout.Dimensions {
	l := view.Language
	day := p.day
	today := p.today(view.TimeLocation)
	if day == "" {
		day = today
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.focusName && gtx.Enabled() {
				p.name.Focus(gtx)
				p.focusName = false
			}
			return fieldPosition(gtx, &origin, func(gtx layout.Context) layout.Dimensions {
				dims := p.name.Layout(gtx, view, ui.FieldOptions{Label: i18n.OnboardingName, Help: func() i18n.MessageID {
					if guided {
						return i18n.OnboardingNameHint
					}
					return i18n.NoMessage
				}()})
				if p.problem == i18n.OnboardingNameRequired && strings.TrimSpace(p.name.Text()) != "" {
					p.problem = i18n.NoMessage
					gtx.Execute(op.InvalidateCmd{})
				}
				return dims
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p.currencyPicker.Layout(gtx, view, ui.PickerField{Label: i18n.SettingsCurrency, Origin: origin, Disabled: !gtx.Enabled()},
				ui.SelectOptions{Items: supportedCurrencyChoices}, p.currency, func(id string) { p.currency = id })
			origin.Y += gtx.Dp(68)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(60))}
		}),
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			if !guided {
				return layout.Dimensions{}
			}
			return fieldPosition(g, &origin, view.Message(l.Text(i18n.OnboardingCurrencyHint), view.Colors.SecondaryInk))
		}),
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			if !guided {
				return layout.Dimensions{}
			}
			return fieldPosition(g, &origin, view.Body(ui.TextLabel, l.Text(i18n.OnboardingHistoryGuide), view.Colors.Ink))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return fieldPosition(gtx, &origin, view.Message(fmt.Sprintf(l.Text(i18n.OnboardingTimezone), view.TimeLocation.String()), view.Colors.SecondaryInk))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.dateOptions.Clicked(gtx) {
				if p.showHistoryDate {
					p.day = ""
				}
				p.showHistoryDate = !p.showHistoryDate
				gtx.Execute(op.InvalidateCmd{})
			}
			label := i18n.OnboardingHistorical
			if p.showHistoryDate {
				label = i18n.OnboardingUseToday
			}
			return fieldPosition(gtx, &origin, view.Button(&p.dateOptions, l.Text(label)))
		}),
	}
	if p.showHistoryDate {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				weekStart := time.Monday
				if view.WeekStart == "sunday" {
					weekStart = time.Sunday
				}
				p.calendar.Layout(gtx, view, ui.PickerField{Label: i18n.OnboardingDate, Origin: origin, Disabled: !gtx.Enabled()},
					ui.DateOptions{Today: today, Max: today, WeekStart: weekStart, Format: view.DateFormat}, day, func(value string) { p.day = value })
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(60))}
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx, children...)
}

func (p *onboardingPage) layoutLanguage(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	p.languagePicker.Layout(gtx, view, ui.PickerField{Label: i18n.SettingsLanguage, Origin: view.Origin, Disabled: !gtx.Enabled() || prefs.busy},
		ui.SelectOptions{Items: []ui.Choice{
			{ID: string(settings.LanguageSystem), Label: l.Text(i18n.SettingsLanguageSystem)},
			{ID: string(i18n.English), Label: l.Text(i18n.SettingsLanguageEn)},
			{ID: string(i18n.SimplifiedChinese), Label: l.Text(i18n.SettingsLanguageZhCN)},
			{ID: string(i18n.TraditionalChinese), Label: l.Text(i18n.SettingsLanguageZhTW)},
			{ID: string(i18n.Japanese), Label: l.Text(i18n.SettingsLanguageJa)},
		}}, string(prefs.saved.Language), func(id string) {
			after := prefs.saved
			after.Language = settings.Language(id)
			prefs.save(prefs.saved, after, nil)
		})
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(60))}
}

func (p *onboardingPage) layoutInitialMembers(gtx layout.Context, view ui.View, prefs *preferenceState, origin image.Point) layout.Dimensions {
	view.Origin = origin
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutLanguage(gtx, view, prefs) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return p.layoutMembers(gtx, view) }))
}

func (p *onboardingPage) layoutMembers(gtx layout.Context, view ui.View) layout.Dimensions {
	l := view.Language
	added := false
	var remove *onboardingMember
	dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(5)}.Layout(gtx,
				layout.Flexed(1, view.Message(l.Text(i18n.OnboardingMembers), view.Colors.Ink)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					added = p.add.Clicked(gtx)
					return view.Button(&p.add, l.Text(i18n.OnboardingAddMember))(gtx)
				}),
			)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return view.List(&p.membersList).Layout(gtx, len(p.members), func(gtx layout.Context, i int) layout.Dimensions {
				m := p.members[i]
				return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.End, Gap: gtx.Dp(6)}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if p.focusMember == m && gtx.Enabled() {
								m.name.Focus(gtx)
								p.focusMember = nil
							}
							dims := m.name.Layout(gtx, view, ui.FieldOptions{Label: i18n.OnboardingMemberName})
							if p.problem == i18n.OnboardingMemberRequired && strings.TrimSpace(m.name.Text()) != "" {
								p.problem = i18n.NoMessage
								gtx.Execute(op.InvalidateCmd{})
							}
							return dims
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if len(p.members) == 1 {
								return layout.Dimensions{}
							}
							if m.remove.Clicked(gtx) {
								remove = m
							}
							return view.Button(&m.remove, l.Text(i18n.OnboardingRemoveMember))(gtx)
						}),
					)
				})
			})
		}),
	)
	if added && strings.TrimSpace(p.members[len(p.members)-1].name.Text()) != "" {
		p.focusMember = &onboardingMember{name: ui.NewTextField(true)}
		p.members = append(p.members, p.focusMember)
		p.membersList.ScrollTo(len(p.members) - 1)
		gtx.Execute(op.InvalidateCmd{})
	}
	if remove != nil {
		p.members = slices.DeleteFunc(p.members, func(m *onboardingMember) bool { return m == remove })
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}
