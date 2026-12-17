package commands

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
)

var Commands = []discord.ApplicationCommandCreate{
	discord.SlashCommandCreate{
		Name:        "ping",
		Description: "Responds Back",
	},
}

func pingCommandHandler(data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
	return e.CreateMessage(discord.MessageCreate{
		Content: "Su Su Sun Sunaris!",
	})
}

func RegisterCommands(h *handler.Mux) {
    h.SlashCommand("/ping", pingCommandHandler)
}