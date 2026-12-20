

// --- phpsession live-test routes (added by testdata/live/install.sh) ---
Route::get('/_t/login/{id}', function (string $id) {
    Illuminate\Support\Facades\Auth::loginUsingId($id);
    // Values Go has no type for: they must survive Go requests byte for byte.
    session()->put('php_obj', new ArrayObject(['a' => 1]));
    session()->put('php_carbon', now());

    return response()->json(['id' => Illuminate\Support\Facades\Auth::id()]);
});

Route::get('/_t/login-remember/{id}', function (string $id) {
    Illuminate\Support\Facades\Auth::loginUsingId($id, true);

    return response()->json(['id' => Illuminate\Support\Facades\Auth::id()]);
});

Route::get('/_t/whoami', fn () => response()->json([
    'id' => Illuminate\Support\Facades\Auth::id(),
    'status' => session('status'),
    'go_value' => session('go_value'),
    'php_obj' => session('php_obj') instanceof ArrayObject ? session('php_obj')->getArrayCopy() : null,
    'php_carbon' => session('php_carbon') instanceof Carbon\CarbonInterface,
    'token' => csrf_token(),
    'error' => session('errors')?->first('email'),
    'inertia_flash' => session('inertia.flash_data'),
    'clear_history' => session('inertia.clear_history'),
    'old_name' => old('name'),
]));

// What inertia-laravel stores: Inertia::flash() + Middleware::reflash() on a
// redirect, Inertia::clearHistory(), and old input from a failed validation.
Route::get('/_t/inertia', function () {
    session()->flash('inertia.flash_data', ['toast' => ['type' => 'php', 'count' => 1]]);
    session(['inertia.clear_history' => true]);
    session()->flashInput(['name' => 'from php']);

    return 'ok';
});

Route::get('/_t/errors', function () {
    session()->flash('errors', (new Illuminate\Support\ViewErrorBag)->put('default', new Illuminate\Support\MessageBag(['email' => ['from php']])));

    return 'ok';
});

Route::get('/_t/flash', function () {
    session()->flash('status', 'from php');

    return 'ok';
});

Route::get('/_t/logout', function () {
    Illuminate\Support\Facades\Auth::logout();
    session()->invalidate();
    session()->regenerateToken();

    return 'ok';
});

Route::post('/_t/post', fn () => 'posted');
