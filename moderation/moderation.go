package moderation

import (
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
)

// TODO Config at some point
var cacheSize = 5
var spamTimeout = 3

var messageCache = make(map[snowflake.ID]map[snowflake.ID][]discord.Message)

func HandleMessage(e *events.MessageCreate) {
	updateCachedMessages(*e.GuildID, e.Message.Author.ID, e.Message)
	if isSpam(*e.GuildID, e.Message.Author.ID) {
		err := TimeoutUser(e.Client(), *e.Message.GuildID, e.Message.Author.ID, time.Duration(time.Duration.Seconds(30)), "User send the same message "+strconv.Itoa(spamTimeout)+" in there last "+strconv.Itoa(cacheSize)+" messages!")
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
