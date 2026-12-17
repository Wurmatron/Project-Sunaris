package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"

	"sunaris/commands"
	"sunaris/moderation"
)

func onMessageCreate(e *events.MessageCreate) {
	// Ignore self
	if e.Message.Author.Bot {
		return
	}
	moderation.HandleMessage(e)
}

func main() {
	// Parse Args
	configPath := flag.String("config", "config.toml", "path to the config file")
	flag.Parse()

	// Load Config
	cfg, err := LoadConfig(*configPath)
	if err != nil {
		panic(err)
	}

	// Start command setup
	commandHandler := handler.New()
	commands.RegisterCommands(commandHandler)

	client, err := disgo.New(cfg.Bot.Token,
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(
				gateway.IntentGuilds,
				gateway.IntentGuildMessages,
				gateway.IntentDirectMessages,
			),
		),
		bot.WithEventListenerFunc(func(e *events.Ready) {
			fmt.Println("Bot is connected as", e.User.Username)
		}),
		// Listeners
		bot.WithEventListeners(commandHandler),
		bot.WithEventListenerFunc(onMessageCreate),
	)
	if err != nil {
		panic(err)
	}

	// Add Commands to Guild
	if err = handler.SyncCommands(client, commands.Commands, []snowflake.ID{cfg.Bot.GuildID}); err != nil {
		panic(err)
	}

	// Close on exit
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		client.Close(ctx)
	}()

	// Connect
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = client.OpenGateway(ctx); err != nil {
		panic(err)
	}

	// Wait to Close
	fmt.Println("Bot is now running. Press CTRL+C to exit.")
	s := make(chan os.Signal, 1)
	signal.Notify(s, syscall.SIGINT, syscall.SIGTERM)
	<-s
	fmt.Println("Shutting down bot...")
}
