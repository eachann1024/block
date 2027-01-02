package ui

import (
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

// mygo 的文本框把 ⌘⇧C/⌘⇧V/⌘⇧A… 当成去掉 Shift 的编辑键直接吞掉，窗口级
// c.Shortcut 永远收不到。文本框获得焦点时（查找栏、代码块、AI 输入框…），
// 插件命令快捷键要先在 OnTextKey 里交给宿主。
var hostChordHandler atomic.Pointer[func(mods ui.Modifiers, key ui.Key) bool]

// SetHostChordHandler 注册宿主的快捷键接管函数：认领返回 true，按键不再进文本框。
func SetHostChordHandler(fn func(mods ui.Modifiers, key ui.Key) bool) {
	if fn == nil {
		hostChordHandler.Store(nil)
		return
	}
	hostChordHandler.Store(&fn)
}

// TakeHostChordKey 将未处理的快捷键组合交给宿主。
func TakeHostChordKey(mods ui.Modifiers, key ui.Key) bool {
	if mods&(ui.Cmd|ui.Ctrl|ui.Alt) == 0 {
		return false
	}
	fn := hostChordHandler.Load()
	return fn != nil && (*fn)(mods, key)
}

// TakeHostChord 直接用作 OnTextKey：文本框没处理的组合键先交给宿主。
func TakeHostChord(k ui.TextKey) bool {
	return TakeHostChordKey(k.Mods, k.Key)
}

// WithHostChords 包一层已有的 OnTextKey：文本框自己的按键优先，剩下的交给宿主。
func WithHostChords(fn func(k ui.TextKey) bool) func(k ui.TextKey) bool {
	return func(k ui.TextKey) bool {
		if fn != nil && fn(k) {
			return true
		}
		return TakeHostChord(k)
	}
}
