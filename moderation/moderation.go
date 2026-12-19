package moderation

import (
	"errors"
	"fmt"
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
	cacheSize            int
	spamTimeout          int
	userSetRegex         []string
	logChannelName       string
	trapChannelName      string
	multichannelCooldown int
)

// Scam
var linkRegex = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bonlyfans\s*\.\s*com\s*/\s*[a-z0-9._-]+`),
}

// Bot Cache
var messageCache = make(map[snowflake.ID]map[snowflake.ID][]discord.Message)
var channelIDCache = make(map[snowflake.ID]map[string]snowflake.ID)

func HandleMessage(e *events.MessageCreate) {
	if e.Message.Author.Bot || e.GuildID == nil {
		return
	}
	// Check trap
	trapChan, err := findChannel(e.Client(), *e.GuildID, trapChannelName)
	if err != nil {
		fmt.Println("Trap Cannel not set!")
	}
	if e.Message.ChannelID == trapChan {
		processTrap(e.Client(), *e.Message.GuildID, e.Message)
	}
	updateCachedMessages(*e.GuildID, e.Message.Author.ID, e.Message)
	if IsLikelyScam(e.Message) {
		guild, _ := e.Client().Rest.GetGuild(*e.Message.GuildID, false)
		LogAction(e.Client(), *e.Message.GuildID, "Kicked User '"+e.Message.Author.Mention()+"("+e.Message.Author.ID.String()+") for `Compromised Account` because they sent `"+e.Message.Content+"` inside "+discord.ChannelMention(e.Message.ChannelID))
		_ = MessageUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "You where kicked from "+guild.Name+" for `Compromised Account`")
		_ = MessageUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "Change your password, Enable 2FA and you can rejoin.`")
		err := KickUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "Sending Compromised Account Sending Scam Link / Messages ("+e.Message.Content+")")
		_ = e.Client().Rest.DeleteMessage(e.ChannelID, e.MessageID, rest.WithReason("Deleted Scam Message, see logs for more info"))
		if err != nil {
			fmt.Println("Failed to kick user '" + e.Message.Author.ID.String() + " for likely being a scammer. (" + err.Error() + ")")
		}
	}
	if isSpam(*e.GuildID, e.Message.Author.ID) {
		// TODO Dynamic Increasing Timeout?
		LogAction(e.Client(), *e.Message.GuildID, "Timing out User "+e.Message.Author.Mention()+" ("+e.Message.Author.ID.String()+") for `1 minute` because they sent `"+e.Message.Content+"` more than `"+strconv.Itoa(spamTimeout)+"` times in a row!")
		err := TimeoutUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, time.Duration(time.Duration.Seconds(60)), "User send the same message "+strconv.Itoa(spamTimeout)+" in there last "+strconv.Itoa(cacheSize)+" messages!")
		_ = e.Client().Rest.DeleteMessage(e.ChannelID, e.MessageID, rest.WithReason("Deleted Spam Message, see logs for more info"))
		if err != nil {
			fmt.Println("Failed to timeout user '" + e.Message.Author.ID.String() + " for spamming. (" + err.Error() + ")")
		}
	}
	if isMultiChannelSpam(*e.GuildID, e.Message.Author.ID) {
		guild, _ := e.Client().Rest.GetGuild(*e.Message.GuildID, false)
		LogAction(e.Client(), *e.Message.GuildID, "Kicked User '"+e.Message.Author.Mention()+"("+e.Message.Author.ID.String()+") for `Compromised Account` because they sent multiple messages in different channels in rapid succession. Last Channel was "+discord.ChannelMention(e.Message.ChannelID))
		_ = MessageUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "You where kicked from "+guild.Name+" for `Compromised Account`")
		_ = MessageUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "Change your password, Enable 2FA and you can rejoin.")
		err := KickUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, "Sending Compromised Account Sending Scam Link / Messages ("+e.Message.Content+")")
		deleteCachedMessages(e.Client(), *e.GuildID, e.Message.Author.ID, "Spamming across multiple channels.")
		if err != nil {
			fmt.Println("Failed to kick user '" + e.Message.Author.ID.String() + " for likely being a scammer. (" + err.Error() + ")")
		}
	}
}

func HandleReactionAdd(e *events.GuildMessageReactionAdd) {
	trapChan, err := findChannel(e.Client(), e.GuildID, trapChannelName)
	if err != nil {
		fmt.Println("Trap Cannel not set!")
	}
	if e.ChannelID == trapChan {
		processTrapReaction(e.Client(), e.GuildID, e)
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

func Init(client *bot.Client) {
	cacheSize = config.Cfg.Moderation.CacheSize
	spamTimeout = config.Cfg.Moderation.SpamTimeout
	userSetRegex = config.Cfg.Moderation.ExtraSpamRegex
	// Load User Set regex
	for _, c := range userSetRegex {
		linkRegex = append(linkRegex, regexp.MustCompile(c))
	}
	logChannelName = config.Cfg.Moderation.LogChannel
	trapChannelName = config.Cfg.Moderation.TrapChannel
	multichannelCooldown = config.Cfg.Moderation.MultiChannelSpamCooldown
}

func LogAction(client *bot.Client, guildID snowflake.ID, message string) {
	channelID, err := findChannel(client, guildID, logChannelName)
	if err != nil {
		fmt.Println("Failed to find log channel!", err.Error())
	}
	_, err = client.Rest.CreateMessage(channelID, discord.NewMessageCreate().WithContent(message))
	if err != nil {
		fmt.Println("Failed to log action! ", err.Error())
	}
}

func findChannel(client *bot.Client, guildID snowflake.ID, name string) (snowflake.ID, error) {
	// Check Cache first
	if val, ok := channelIDCache[guildID][name]; ok {
		return val, nil
	}
	// Attempt to find log channel
	channels, err := client.Rest.GetGuildChannels(guildID)
	if err != nil {
		return snowflake.MustParse("0"), err
	}
	for _, channel := range channels {
		if strings.EqualFold(channel.Name(), name) {
			channelIDCache[guildID] = map[string]snowflake.ID{name: channel.ID()}
			return channel.ID(), nil
		}
	}
	return snowflake.MustParse("0"), errors.New("unable to find log channel")
}

func processTrap(client *bot.Client, guildID snowflake.ID, message discord.Message) {
	err := KickUser(client, guildID, message.Author.ID, "User send a message in the trap channel!")
	if err != nil {
		fmt.Println("Failed to kick user for typing in trap channel! ", err.Error())
	}
	LogAction(client, guildID, "Kicked User '"+message.Author.Mention()+"("+message.Author.ID.String()+") for `Trap Channel` because they sent `"+message.Content+"` inside "+discord.ChannelMention(message.ChannelID))
	_ = client.Rest.DeleteMessage(message.ChannelID, message.ID, rest.WithReason("Cleaning up Trap Message"))
	if err != nil {
		fmt.Println("Failed to Delete message in trap channel. ", err.Error())
	}
	messageCache[guildID][message.Author.ID] = nil
}

func processTrapReaction(client *bot.Client, guildID snowflake.ID, e *events.GuildMessageReactionAdd) {
	err := KickUser(client, guildID, e.UserID, "User reacted in the trap channel!")
	if err != nil {
		fmt.Println("Failed to kick user for typing in trap channel! ", err.Error())
	}
	LogAction(client, guildID, "Kicked User '"+e.Member.Mention()+"("+e.Member.User.ID.String()+") for `Trap Channel` because they reacted with `"+e.Emoji.Reaction()+"` inside "+discord.ChannelMention(e.ChannelID))
	_ = client.Rest.RemoveUserReaction(e.ChannelID, e.MessageID, e.Emoji.Reaction(), e.UserID)
	if err != nil {
		fmt.Println("Failed to delete reaction in trap channel. ", err.Error())
	}
	messageCache[guildID][e.UserID] = nil
}

func SetupTrapChannel(client *bot.Client, guildID snowflake.ID) {
	trapChanID, err := findChannel(client, guildID, trapChannelName)
	if err != nil {
		fmt.Println("Unable to find trap channel", err.Error())
		return
	}
	if !wipeTrapChannel(client, trapChanID) {
		embed := discord.NewEmbed().
			WithTitle("The Human Test").
			WithDescription("Are you a human? If so dont type or react here").
			WithColor(0xFF0000).
			WithTimestamp(time.Now())
		msg, err := client.Rest.CreateMessage(trapChanID, discord.NewMessageCreate().AddEmbeds(embed))
		if err != nil {
			fmt.Println("Failed to create trap channel message. ", err.Error())
		}
		_ = client.Rest.AddReaction(msg.ChannelID, msg.ID, "🤦")
	}
}

func wipeTrapChannel(client *bot.Client, channelID snowflake.ID) bool {
	page := client.Rest.GetMessagesPage(channelID, 0, 100)
	var channelMessages []discord.Message
	for page.Previous() {
		channelMessages = append(channelMessages, page.Items...)
	}
	hasMessage := false
	for _, m := range channelMessages {
		if !m.Author.Bot {
			_ = client.Rest.DeleteMessage(channelID, m.ID, rest.WithReason("Cleaning up Trap Message"))
		} else {
			for _, e := range m.Embeds {
				if e.Title == "The Human Test" {
					hasMessage = true
				}
			}
		}
	}
	return hasMessage
}

func isMultiChannelSpam(guildID snowflake.ID, userID snowflake.ID) bool {
	// Needs full history
	if len(messageCache[guildID][userID]) < cacheSize {
		return false
	}
	configTime := time.Duration(multichannelCooldown) * time.Second
	previousChannel := messageCache[guildID][userID][0].ChannelID
	prevTime := messageCache[guildID][userID][0].CreatedAt
	dangerCount := 0
	for i := 1; i < cacheSize; i++ {
		if messageCache[guildID][userID][i].ChannelID != previousChannel {
			if prevTime.Add(configTime).After(messageCache[guildID][userID][i].CreatedAt) {
				dangerCount++
			}
		}
		previousChannel = messageCache[guildID][userID][i].ChannelID
	}
	return dangerCount >= 3 // TODO Config, though not sure its needed, 3 strikes and you're out
}

func deleteCachedMessages(client *bot.Client, guildID snowflake.ID, userID snowflake.ID, reason string) {
	for _, m := range messageCache[guildID][userID] { //  TODO Is this a good idea? in case of insane cache size
		err := client.Rest.DeleteMessage(m.ChannelID, m.ID, rest.WithReason(reason))
		if err != nil {
			fmt.Println("Failed to delete message in "+m.ChannelID.String(), err.Error())
		}
	}
	messageCache[guildID][userID] = nil
}
