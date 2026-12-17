package command

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/phemera-dev/phemera/authority/internal/server"
)

func deleteUnreferencedSecretsCommand() *cli.Command {
	return &cli.Command{
		Name:  "delete-unreferenced-secrets",
		Usage: "delete the stored passwords and private keys that no asset refers to, then exit",
		Description: "Deletes each value that was stored more than an hour ago and that no asset refers to,\n" +
			"like the value of an asset that couldn't be created. Run it regularly, like from a CronJob.",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			cfg, err := setUp(cmd)
			if err != nil {
				return err
			}

			return withMigrateHint(server.DeleteUnreferencedSecrets(ctx, cfg.Database.URL))
		},
	}
}
