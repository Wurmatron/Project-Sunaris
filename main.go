package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sunaris/config"
	"syscall"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"

	"sunaris/commands"
	"sunaris/moderation"
)

func main() {
	// Parse Args
	configPath := flag.String("config", "config.toml", "path to the config file")
	flag.Parse()

	// Load Config
	_, err := config.LoadConfig(*configPath)
	if err != nil {
		panic(err)
	}

	// Start command setup
	commandHandler := handler.New()
	commands.RegisterCommands(commandHandler)

	client, err := disgo.New(config.Cfg.Bot.Token,
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(
				gateway.IntentGuilds,
				gateway.IntentGuildMessages,
				gateway.IntentGuildMessageReactions,
				gateway.IntentDirectMessages,
				gateway.IntentMessageContent,
			),
		),
		bot.WithCacheConfigOpts(
			cache.WithCaches(cache.FlagGuilds),
		),
		bot.WithEventListenerFunc(func(e *events.Ready) {
			fmt.Printf("Bot is connected as %s (%s) \n", e.User.Username, e.User.ID.String())
		}),
		// Listeners
		bot.WithEventListeners(commandHandler),
		bot.WithEventListenerFunc(onMessageCreate),
		bot.WithEventListenerFunc(onGuildLoad),
		bot.WithEventListenerFunc(onReactAdd),
	)
	if err != nil {
		panic(err)
	}
	// Setup Modules
	moderation.Init(client)

	// Add Commands to Guild
	if err = handler.SyncCommands(client, commands.Commands, []snowflake.ID{config.Cfg.Bot.GuildID}); err != nil {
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

func onMessageCreate(e *events.MessageCreate) {
	// Ignore self
	if e.Message.Author.Bot {
		return
	}
	moderation.HandleMessage(e)
}

func onGuildLoad(e *events.GuildsReady) {
	fmt.Println("Current Guilds")
	for guild := range e.Client().Caches.Guilds() {
		fmt.Printf("%s (%s)\n", guild.Name, guild.ID)
		moderation.SetupTrapChannel(e.Client(), guild.ID)
	}
}

func onReactAdd(e *events.GuildMessageReactionAdd) {
	// Ignore self
	if e.Member.User.Bot {
		return
	}
	moderation.HandleReactionAdd(e)
}
