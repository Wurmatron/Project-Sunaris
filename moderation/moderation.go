package moderation

import (
	"errors"
	"log"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sunaris/config"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
)

// Spam
var (
	cacheSize      int
	spamTimeout    int
	userSetRegex   []string
	logChannelName string
)

// Scam
var linkRegex = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bonlyfans\s*\.\s*com\s*/\s*[a-z0-9._-]+`),
}

// Bot Cache
var messageCache = make(map[snowflake.ID]map[snowflake.ID][]discord.Message)
var logChannelID = make(map[snowflake.ID]snowflake.ID)

func HandleMessage(e *events.MessageCreate) {
	if e.Message.Author.Bot || e.GuildID == nil {
		return
	}
	updateCachedMessages(*e.GuildID, e.Message.Author.ID, e.Message)
	if IsLikelyScam(e.Message) {
		guild, _ := e.Client().Rest.GetGuild(*e.Message.GuildID, false)
		LogAction(e.Client(), *e.Message.GuildID, "Kicked User '"+e.Message.Author.Mention()+"("+e.Message.Author.ID.String()+") for `Compromised Account` because they sent `"+e.Message.Content+"` inside "+discord.ChannelMention(e.Message.ChannelID))
		_ = MessageUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "You where kicked from "+guild.Name+" for `Compromised Account`")
		_ = MessageUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "Change your password, Enable 2FA and you can rejoin.`")
		err := KickUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "Sending Compromised Account Sending Scam Link / Messages ("+e.Message.Content+")")
		if err != nil {
			slog.Warn("Failed to kick user '" + e.Message.Author.ID.String() + " for likely being a scammer. (" + err.Error() + ")")
		}
	}
	if isSpam(*e.GuildID, e.Message.Author.ID) {
		// TODO Dynamic Increasing Timeout?
		LogAction(e.Client(), *e.Message.GuildID, "Timing out User "+e.Message.Author.Mention()+" ("+e.Message.Author.ID.String()+") for `1 minute` because they sent `"+e.Message.Content+"` more than `"+strconv.Itoa(spamTimeout)+"` times in a row!")
		err := TimeoutUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, time.Duration(time.Duration.Seconds(60)), "User send the same message "+strconv.Itoa(spamTimeout)+" in there last "+strconv.Itoa(cacheSize)+" messages!")
		if err != nil {
			slog.Warn("Failed to timeout user '" + e.Message.Author.ID.String() + " for spamming. (" + err.Error() + ")")
		}
	}
}

func updateCachedMessages(guild snowflake.ID, user snowflake.ID, message discord.Message) {
	// Make sure server exists first
	if _, k := messageCache[guild]; !k {
		messageCache[guild] = make(map[snowflake.ID][]discord.Message)
	}
	if m, ok := messageCache[guild][user]; ok { // Check for existing messages
		if len(m) >= cacheSize {
			messageCache[guild][user] = append(m[1:], message)
		} else {
			messageCache[guild][user] = append(m, message)
		}
	} else { // First User Message
		messageCache[guild][user] = []discord.Message{message}
	}
}

func isSpam(guild snowflake.ID, user snowflake.ID) bool {
	if len(messageCache[guild][user]) < spamTimeout {
		return false
	}
	// TODO Role bypass config
	dupe := make(map[snowflake.ID]int)
	for i := range len(messageCache[guild][user]) {
		// User may just be sending pictures (We dont check for duplicates of this, because its expensive)
		if len(messageCache[guild][user][i].Attachments) > 0 {
			continue
		}
		// Check if Message content is the same
		for x := range len(messageCache[guild][user]) - 1 {
			if strings.EqualFold(messageCache[guild][user][i].Content, messageCache[guild][user][(x)%len(messageCache[guild][user])].Content) {
				dupe[messageCache[guild][user][i].ID]++
				// Skip if its already failed
				if dupe[messageCache[guild][user][i].ID] >= spamTimeout {
					return true
				}
			}
		}
	}
	// Check Duplicate Count
	for _, i := range dupe {
		if i >= spamTimeout {
			return true
		}
	}
	return false
}

func IsLikelyScam(message discord.Message) bool {
	// Basic Regex Check
	for _, regex := range linkRegex {
		if regex.MatchString(message.Content) {
			return true
		}
	}
	return false
}

func TimeoutUser(client *bot.Client, guildID, userID snowflake.ID, duration time.Duration, reason string) error {
	until := time.Now().Add(duration)
	_, err := client.Rest.UpdateMember(
		guildID,
		userID,
		discord.MemberUpdate{
			CommunicationDisabledUntil: omit.NewPtr(until),
		},
		rest.WithReason(reason),
	)
	return err
}

func KickUser(client *bot.Client, guildID, userID snowflake.ID, message string) error {
	return client.Rest.RemoveMember(guildID, userID, rest.WithReason(message))
}

func MessageUser(client *bot.Client, guildID snowflake.ID, userID snowflake.ID, message string) error {
	// Make sure DM's are open
	dmChannel, err := client.Rest.CreateDMChannel(userID)
	if err != nil {
		return err
	}
	// Send DM to User
	_, err = client.Rest.CreateMessage(dmChannel.ID(), discord.NewMessageCreate().WithContent(message))
	return err
}

func Init() {
	cacheSize = config.Cfg.Moderation.CacheSize
	spamTimeout = config.Cfg.Moderation.SpamTimeout
	userSetRegex = config.Cfg.Moderation.ExtraSpamRegex
	// Load User Set regex
	for _, c := range userSetRegex {
		linkRegex = append(linkRegex, regexp.MustCompile(c))
	}
	logChannelName = config.Cfg.Moderation.LogChannel
}

func LogAction(client *bot.Client, guildID snowflake.ID, message string) {
	channelID, err := findLogChannel(client, guildID)
	if err != nil {
		log.Println("Failed to find log channel!", err.Error())
	}
	_, err = client.Rest.CreateMessage(channelID, discord.NewMessageCreate().WithContent(message))
	if err != nil {
		log.Println("Failed to log action! ", err.Error())
	}
}

func findLogChannel(client *bot.Client, guildID snowflake.ID) (snowflake.ID, error) {
	// Check Cache first
	if val, ok := logChannelID[guildID]; ok {
		return val, nil
	}
	// Attempt to find log channel
	channels, err := client.Rest.GetGuildChannels(guildID)
	if err != nil {
		return snowflake.MustParse("0"), err
	}
	for _, channel := range channels {
		if strings.EqualFold(channel.Name(), logChannelName) {
			return channel.ID(), nil
		}
	}
	return snowflake.MustParse("0"), errors.New("unable to find log channel")
}
