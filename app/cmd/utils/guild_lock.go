package utils

import "sync"

// guildLocks はサーバーごとの排他のロック。キーは GuildID、値は *sync.Mutex。
// ミュート状態は持たない。状態の正は会議 VC の権限の上書き。
// `m` と管理者の VC 移動を、サーバーごとに直列にする。
var guildLocks sync.Map

// LockGuild は指定サーバーのロックを取り、解除の関数を返す。
func LockGuild(guildID string) (unlock func()) {
	v, _ := guildLocks.LoadOrStore(guildID, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
