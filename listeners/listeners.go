package listeners

import laravel "go.laravel.com"

var All = []laravel.Listener{
	laravel.Listen(HandleExample),
	laravel.Listen(HandleQueueJobProcessed),
	laravel.Listen(HandleQueueJobFailed),
}
