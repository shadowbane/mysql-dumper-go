package commands

import (
	"context"
	"flag"
	"fmt"

	"go.laravel.com/console"

	"app/services"
)

type SecretsKeygen struct {
	force bool
}

func (*SecretsKeygen) Name() string { return "secrets:keygen" }
func (*SecretsKeygen) Description() string {
	return "Generate a new ML-KEM-1024 master encryption key at SECRETS_KEY_PATH"
}

func (c *SecretsKeygen) Flags(fs *flag.FlagSet) {
	fs.BoolVar(&c.force, "force", false, "Overwrite an existing master key file (invalidates previously encrypted secrets)")
}

func (c *SecretsKeygen) Run(ctx context.Context, out *console.Console) error {
	vault := services.From(ctx).Vault
	if err := vault.GenerateKey(c.force); err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Generated ML-KEM-1024 master key at %s (mode 0600).", vault.KeyPath()))
	return nil
}
