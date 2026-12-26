package uiapp

import (
	"fmt"
	"maps"
	"strings"

	"github.com/Stars76/Xi/internal/notes"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// The templates of the notes, in the settings.

var templateKinds = [3]string{"daily", "task", "weekly"}

func (a *App) loadTemplateDrafts() {
	var stored store.ExportTemplate
	a.Store.GetJSON(store.KeyExportTemplate, &stored)
	for i, kind := range templateKinds {
		a.tplSaved[i] = notes.Pick(&stored, kind).Text
	}
	a.tplDraft, a.tplPreviewOf = a.tplSaved, ""
}

// saveTemplate makes text the template of the kind i.
func (a *App) saveTemplate(i int, text string) {
	var stored store.ExportTemplate
	a.Store.GetJSON(store.KeyExportTemplate, &stored)
	kind := templateKinds[i]
	if stored.Templates = maps.Clone(stored.Templates); stored.Templates == nil {
		stored.Templates = map[string]store.NoteTemplateEntry{}
	}
	if def := notes.DefaultTemplates[kind]; text == def.Text {
		delete(stored.Templates, kind)
	} else {
		stored.Templates[kind] = store.NoteTemplateEntry{Name: def.Name, Text: text}
	}
	a.Store.SetJSON(store.KeyExportTemplate, stored)
	a.tplDraft[i], a.tplSaved[i] = text, text
}

func (a *App) renderTemplates(c *ui.Context, p Palette) {
	small := func(label string) ui.Element {
		return ui.Button(c.Key("tpl-"+label), label).Height(28).Padding(0, 12).FontSize(12)
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "笔记模板").FontSize(16).FontWeight(700).TextColor(p.Navy)
		ui.Text(c, "复盘和周报按这里的模板写成 Markdown：复制后直接粘贴进 Obsidian、Notion，或存为 .md 文件。").FontSize(13).TextColor(p.Ink3)
		ui.Segmented(c, &a.tplTab, "每日复盘", "单任务", "周报").Label("选择模板").AlignSelf(ui.Start)

		i, kind := a.tplTab, templateKinds[a.tplTab]
		def, draft := notes.DefaultTemplates[kind], &a.tplDraft[i]
		area := ui.TextArea(c.Key("tpl-ed-"+kind), draft).Font(FontMono).FontSize(12).Lines(8, 30).Label("模板内容")
		if area.Bounds().W == 0 {
			area.SetTextSelection(0, 0) // it opens at the beginning
		}

		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "插入").FontSize(12).TextColor(p.Ink3).SingleLine()
			for _, w := range notes.Words(kind) {
				b := ui.ButtonBase(c.Key("tpl-word-"+w.Text)).Height(24).Padding(0, 9).Radius(999).Background(p.Surface).
					Border(1, p.Line).Transition(colorFadeFast).Label("插入 " + w.What).Tooltip(w.Text)
				if b.Hovered() {
					b.Background(p.AccentSoft).Border(1, p.Blue)
				}
				b.Children(func() { ui.Text(c, w.What).FontSize(12).TextColor(p.BlueDeep).SingleLine() })
				if b.Clicked() {
					from, to := area.TextSelection()
					area.ReplaceText(from, to, w.Text)
					area.Focus()
				}
			}
		})

		changed := *draft != a.tplSaved[i]
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if outlineBtn(c, "保存模板", 12, p).Height(28).Padding(0, 12).Disabled(!changed).Clicked() {
				switch {
				case strings.TrimSpace(*draft) == "":
					c.Toast("模板是空的，想要原来的请点“恢复默认”")
				case len(*draft) > store.MaxTemplateLen:
					c.Toast(fmt.Sprintf("模板太长了，最多 %d KB", store.MaxTemplateLen>>10))
				default:
					a.saveTemplate(i, *draft)
					c.Toast("模板已保存")
				}
			}
			preview := "预览"
			if a.tplShowPrev {
				preview = "收起预览"
			}
			if small(preview).Clicked() {
				a.tplShowPrev, a.tplPreviewOf = !a.tplShowPrev, ""
			}
			if small("恢复默认").Disabled(*draft == def.Text && !changed).Clicked() {
				was, saved := *draft, a.tplSaved[i]
				a.saveTemplate(i, def.Text)
				a.undoable(c, "「"+def.Name+"」已恢复默认模板", func() {
					a.saveTemplate(i, saved)
					a.tplDraft[i] = was
				})
			}
			if changed {
				ui.Text(c, "有未保存的修改").FontSize(12).TextColor(p.WarnInk).SingleLine()
			}
		})

		if a.tplShowPrev {
			if of := kind + a.Todo.TodayKey() + *draft; a.tplPreviewOf != of {
				a.tplPreviewOf, a.tplPreview = of, notes.Preview(a.Store, kind, *draft, a.now())
			}
			ui.Column(c).FillWidth().Padding(10, 12).Radius(8).Background(p.Surface).Border(1, p.Line).Children(func() {
				ui.Text(c, a.tplPreview).Font(FontMono).FontSize(12).TextColor(p.Ink2).Selectable()
			})
		}
	})
}
