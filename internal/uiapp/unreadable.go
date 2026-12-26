package uiapp

import "github.com/Stars76/Xi/internal/store"

// UnreadableChoice is what the user wants done about a data file that is there but can't be read.
type UnreadableChoice int

const (
	QuitApp    UnreadableChoice = iota // leave everything as it is
	RetryRead                          // read it again
	OpenBackup                         // keep it under another name and start from the newest backup
)

func unreadableMessage(err error) string {
	return "数据文件读不出来，可能正被杀毒、同步或备份软件占用。你的数据没有被改动。\n\n" +
		"重试：再读一次。\n" +
		"继续：先用最近一次的备份打开（没有备份就从空白开始）。原文件会改名保留，之后可以在“设置 → 从备份导入”里选它读回来。\n" +
		"取消：退出汐。\n\n" +
		err.Error()
}

// openStore loads the data and reports whether the app can start. While the data file can't be read,
// ask decides what happens; without it the app doesn't start.
func openStore(st *store.Store, ask func(error) UnreadableChoice) bool {
	res := st.Load()
	for res.Err != nil {
		choice := QuitApp
		if ask != nil {
			choice = ask(res.Err)
		}
		switch choice {
		case RetryRead:
			res = st.Load()
		case OpenBackup:
			res = st.OpenBackup()
		default:
			return false
		}
	}
	return true
}
