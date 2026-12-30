package app

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
)

//go:embed locales/*.json
var localeFiles embed.FS

var dictionaries = func() map[string]map[string]string {
	all := map[string]map[string]string{}
	for _, lang := range []string{"en", "zh-Hans"} {
		data, err := localeFiles.ReadFile("locales/" + lang + ".json")
		if err != nil {
			panic(err)
		}
		var dict map[string]string
		if err = json.Unmarshal(data, &dict); err != nil {
			panic(err)
		}
		all[lang] = dict
	}
	return all
}()

func initializeLanguages() {
	// Declare supported languages so MyGo resolves Chinese locales accurately.
	mygo.App.SetLanguages("en", "zh-Hans")
}

func normalizeLocale(lang string) string {
	if strings.HasPrefix(lang, "zh") {
		return "zh-Hans"
	}
	return "en"
}

func (a *app) resolveLocale() string {
	lang := a.prefs.Language
	if lang == "system" {
		if a.window != nil {
			lang = mygo.App.Locale()
		} else {
			lang = "zh-Hans"
		}
	}
	return normalizeLocale(lang)
}

func (a *app) translateFor(loc, key string, args ...any) string {
	text := dictionaries[loc][key]
	if text == "" {
		text = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(text, args...)
	}
	return text
}

// tr translates immediately using the current resolved locale (safe in handlers/tests).
func (a *app) tr(key string, args ...any) string {
	return a.translateFor(a.lang.Peek(), key, args...)
}

// t returns a reactive StringValue that updates whenever the app language changes.
func (a *app) t(key string, args ...any) func() string {
	return func() string {
		return a.translateFor(a.lang.Get(), key, args...)
	}
}

func (a *app) syncLocaleSignal() {
	a.lang.Set(a.resolveLocale())
}

func (a *app) setLocale() {
	tag := a.prefs.Language
	if tag == "system" {
		tag = ""
	}
	mygo.App.SetLocale(tag)
}

func (a *app) applyLocale() {
	a.syncLocaleSignal()
	if a.window == nil {
		return
	}
	a.setLocale()
	mygo.App.SetMenu(a.applicationMenu())
}

type message struct {
	key  string
	args []any
}

func msg(key string, args ...any) message { return message{key, args} }
func (m message) text(a *app) string      { return a.tr(m.key, m.args...) }
func (m message) textReactive(a *app) string {
	return a.translateFor(a.lang.Get(), m.key, m.args...)
}
