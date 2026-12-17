package main

import (
	"context"
	"fmt"

	"gentalent/internal/messaging/infra/beeper"
)

func beeperLogin(ctx context.Context, call invocation, args []string) error {
	if _, err := parseFlags(newFlags(call, "beeper-login"), args); err != nil {
		return err
	}
	cfg, err := loadConfig(call.config)
	if err != nil {
		return err
	}
	path, err := cfg.tokenFile()
	if err != nil {
		return err
	}
	groups, _, err := cfg.selectGroups("")
	if err != nil {
		return err
	}
	fmt.Fprintln(call.out, `In Beeper Desktop, look for "Approve connection" for GenTalent.
Turn on "Allow sensitive actions" so the bot can reply. Set "Expires in" to "Never", then click "Approve".
If hidden, run gtk-launch Beeper. If off-screen on Windows, select it with Alt+Tab and use Win+Shift+Left or Right.`)
	err = beeper.Authorize(ctx, cfg.BeeperURL, func(token string) error {
		for _, g := range groups {
			client, err := beeper.New(cfg.BeeperURL, token, g.group())
			if err != nil {
				return err
			}
			if err := client.VerifyChat(ctx); err != nil {
				return prefixGroupError(g.Name, err)
			}
		}
		return beeper.WriteToken(path, token)
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(call.out, "Verified all configured groups and saved a non-expiring token privately. Restart GenTalent to use it.")
	return nil
}
