package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Inspire{},
	&DispatchScheduled{},
	&CleanupBackups{},
	&ReconcileBackups{},
	&SecretsKeygen{},
}
