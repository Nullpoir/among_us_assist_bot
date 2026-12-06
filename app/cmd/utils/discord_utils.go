package utils

import (
	"errors"
	"fmt"
	"log"

	"github.com/bwmarrin/discordgo"
)

// ChannelNameFromID はチャンネルIDから名前を解決する。
// キャッシュの失敗は REST に回すため、ここではキャッシュのエラーを返さない。
func ChannelNameFromID(c DiscordClient, channelID string) (string, error) {
	if ch, err := c.CachedChannel(channelID); err == nil {
		return ch.Name, nil
	}
	ch, err := c.Channel(channelID)
	if err != nil {
		return "", err
	}
	return ch.Name, nil
}

// ChannelIDFromName はチャンネル名からIDを解決する
func ChannelIDFromName(c DiscordClient, guildID string, channelName string) (string, error) {
	guild, err := c.CachedGuild(guildID)
	if err != nil {
		return "", fmt.Errorf("guild取得失敗: %w", err)
	}

	for _, ch := range guild.Channels {
		if ch.Name == channelName {
			return ch.ID, nil
		}
	}

	return "", fmt.Errorf("チャンネル '%s' が見つかりません", channelName)
}

// RoleIDFromName はロール名からIDを解決する
func RoleIDFromName(c DiscordClient, guildID string, roleName string) (string, error) {
	guild, err := c.CachedGuild(guildID)
	if err != nil {
		return "", fmt.Errorf("guild取得失敗: %w", err)
	}

	for _, role := range guild.Roles {
		if role.Name == roleName {
			return role.ID, nil
		}
	}

	return "", fmt.Errorf("ロール '%s' が見つかりません", roleName)
}

// SetChannelSpeakPermission は指定ロールのSPEAK権限をトグルする。
// ch は呼び出し側が Discord から取得したチャンネルで、既存の上書きを読むのに使う。ここでは取得し直さない。
func SetChannelSpeakPermission(c DiscordClient, ch *discordgo.Channel, roleID string, mute bool) error {
	// 既存のpermission overwriteを探す
	var existingAllow, existingDeny int64
	found := false
	for _, ow := range ch.PermissionOverwrites {
		if ow.ID == roleID && ow.Type == discordgo.PermissionOverwriteTypeRole {
			existingAllow = ow.Allow
			existingDeny = ow.Deny
			found = true
			break
		}
	}

	if mute {
		existingDeny |= discordgo.PermissionVoiceSpeak
		existingAllow &^= discordgo.PermissionVoiceSpeak
	} else {
		existingDeny &^= discordgo.PermissionVoiceSpeak
		// allowには明示的に追加しない（サーバーロール設定に委ねる）
	}

	if !found && !mute {
		// overwriteが存在せず、ミュート解除の場合は何もしない
		log.Println("permission overwriteが存在しないため、ミュート解除不要")
		return nil
	}

	return c.ChannelPermissionSet(ch.ID, roleID, discordgo.PermissionOverwriteTypeRole, existingAllow, existingDeny)
}

// IsUserAdmin はユーザーがADMINISTRATOR権限を持つかを判定する。
// メンバーのロールはキャッシュを先に見て、無ければ Discord に問う。
// 判定できないときは false とエラーを返す。権限が無いときは false と nil を返す。
func IsUserAdmin(c DiscordClient, guildID string, userID string) (bool, error) {
	member, err := c.CachedMember(guildID, userID)
	if err != nil {
		member, err = c.GuildMember(guildID, userID)
		if err != nil {
			return false, fmt.Errorf("メンバー取得失敗: %w", err)
		}
	}

	guild, err := c.CachedGuild(guildID)
	if err != nil {
		return false, fmt.Errorf("guild取得失敗: %w", err)
	}

	for _, role := range guild.Roles {
		for _, memberRoleID := range member.Roles {
			if role.ID == memberRoleID && (role.Permissions&discordgo.PermissionAdministrator) != 0 {
				return true, nil
			}
		}
	}

	// サーバーオーナーも管理者扱い
	return guild.OwnerID == userID, nil
}

// GetAdminUserIDsInVoiceChannel は指定VCにいる管理者ユーザーのIDを返す。
// 1 人分の失敗ではその人を外して続ける。列挙できた ID と、失敗をまとめたエラーを返す。管理者 0 人はエラーにしない。
func GetAdminUserIDsInVoiceChannel(c DiscordClient, guildID string, voiceChannelName string) ([]string, error) {
	guild, err := c.CachedGuild(guildID)
	if err != nil {
		return nil, fmt.Errorf("guild取得失敗: %w", err)
	}

	var adminIDs []string
	var errs []error
	for _, vs := range guild.VoiceStates {
		chName, err := ChannelNameFromID(c, vs.ChannelID)
		if err != nil {
			errs = append(errs, fmt.Errorf("ユーザー %s のチャンネル名の取得失敗: %w", vs.UserID, err))
			continue
		}
		if chName != voiceChannelName {
			continue
		}
		isAdmin, err := IsUserAdmin(c, guildID, vs.UserID)
		if err != nil {
			errs = append(errs, fmt.Errorf("ユーザー %s の管理者判定失敗: %w", vs.UserID, err))
			continue
		}
		if isAdmin {
			adminIDs = append(adminIDs, vs.UserID)
		}
	}

	return adminIDs, errors.Join(errs...)
}

// IsChannelSpeakDenied は、チャンネルの上書きが指定ロールの SPEAK を拒否しているかを返す。
// ch は呼び出し側が Discord から取得したチャンネル。上書きが未作成なら false を返す。
func IsChannelSpeakDenied(ch *discordgo.Channel, roleID string) bool {
	for _, ow := range ch.PermissionOverwrites {
		if ow.ID == roleID && ow.Type == discordgo.PermissionOverwriteTypeRole {
			return (ow.Deny & discordgo.PermissionVoiceSpeak) != 0
		}
	}

	return false
}
